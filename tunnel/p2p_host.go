package tunnel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-gost/core/listener"
	"github.com/go-gost/core/logger"
	"github.com/go-gost/core/metadata"
	"github.com/go-gost/core/observer/stats"
	"github.com/go-gost/p2p"
	"github.com/go-gost/p2p/endpoint"
	cfg "github.com/go-gost/wisper/config"
	"github.com/go-gost/wisper/event"
	xstats "github.com/go-gost/x/observer/stats"
	stats_wrapper "github.com/go-gost/x/observer/stats/wrapper"
)

// p2pBacklog bounds each peer route's undelivered inbound streams; overflow is
// dropped (the transport is lossy by design).
var p2pBacklog = 64

const (
	// p2pPendingTTL is how long a refused knock stays listed after the last
	// one. The record is a nudge to act on, not a log.
	p2pPendingTTL = 10 * time.Minute
	// p2pPendingMax bounds the list. Anyone who can reach the relay can append
	// to it by connecting, so it must not be able to grow.
	p2pPendingMax = 32
)

// p2pHostTeardownGrace keeps the relay registration alive across the gap
// between an entrypoint closing and its replacement starting. A restart is the
// common case: tearing the host down immediately forces a fresh relay
// registration, which can blackhole for tens of seconds. The timer is cancelled
// by the next acquire; an intentional stop still closes the host after this.
var p2pHostTeardownGrace = 30 * time.Second

// pendingPeer is one key that knocked while on no allowlist: the record behind
// a "requesting peer" row.
type pendingPeer struct {
	Key       string
	FirstSeen time.Time
	LastSeen  time.Time
	Attempts  int
}

// PendingPeer is a refused knock as the API reads it.
type PendingPeer struct {
	Key       string
	FirstSeen time.Time
	LastSeen  time.Time
	Attempts  int
}

// P2PHostKeyPath is the process-wide p2p identity: <config dir>/p2p/host.key
// (0600, created on first use by wisper). One host, one identity, shared by
// every p2p tunnel and entrypoint. p2p itself never creates the file; it only
// consumes the key passed in Config.Key. It hangs off the app's config
// directory rather than $XDG_CONFIG_HOME: Android defines neither that nor
// $HOME, and the desktop default config directory already is
// $XDG_CONFIG_HOME/wisper.
func P2PHostKeyPath() string {
	return filepath.Join(cfg.Dir(), "p2p", "host.key")
}

// p2pHostManager owns the process-wide host: refcounted lifetime, the inbound
// accept loop, and the peer-key → tunnel routes.
type p2pHostManager struct {
	mu         sync.Mutex
	host       *endpoint.Endpoint
	ln         net.Listener
	routes     map[string]*peerListener
	meshRoutes map[string]*MeshRoute
	meshKnown  map[string]struct{}
	pending    map[string]*pendingPeer
	refs       int
	teardown   *time.Timer
	// sig is the settings signature the host was built with; a change rebuilds
	// it (see p2pHostSig).
	sig string
}

var p2pHost = &p2pHostManager{
	routes:     make(map[string]*peerListener),
	meshRoutes: make(map[string]*MeshRoute),
	meshKnown:  make(map[string]struct{}),
}

// AcquireP2PHost returns the process-wide p2p host, starting it on first use
// (key + relay + accept loop), and takes a reference on it. Every
// AcquireP2PHost must be matched by exactly one ReleaseP2PHost, or the host
// never shuts down.
//
// ctx carries the caller's action id (an HTTP request's, or Background on a
// path with no action), so the host's Listen seam call names it in its log
// line. The host outlives the call: ctx is read for that label only, never for
// cancellation.
func AcquireP2PHost(ctx context.Context) (*endpoint.Endpoint, error) { return p2pHost.acquire(ctx) }

// ReleaseP2PHost gives one reference back; the last one stops the host, its
// accept loop and every peer route. Releasing without a matching acquire
// would cut someone else's reference short.
func ReleaseP2PHost() { p2pHost.release() }

// ReconnectP2PRelay forces the shared host to register with the relay again,
// for a caller that knows the platform's default network changed: an existing
// socket stays bound to the network it was created on, so after a Wi-Fi <->
// cellular switch the old relay connection can keep writing into a path that
// no longer routes while every status still reads connected. It reports
// whether a host was up and its relay connection torn down; no acquired host
// is simply false, not an error.
func ReconnectP2PRelay(cause string) bool {
	p2pHost.mu.Lock()
	h := p2pHost.host
	p2pHost.mu.Unlock()
	if h == nil {
		return false
	}
	return h.ReconnectRelay(cause)
}

// P2PHostPublicKey returns the shared host's base64 public key — the value a
// peer's p2p entrypoint dials — materializing the identity on demand so the
// settings page can always show it. Errors are logged and reported as "".
func P2PHostPublicKey() string {
	pub, err := EnsureP2PIdentity()
	if err != nil {
		slog.Warn("p2p identity", "err", err)
	}
	return pub
}

// EnsureP2PIdentity returns the process-wide p2p public key, creating the
// identity file on first use. Wisper owns generation and storage: p2p only
// consumes the key, so no host has to run (or even exist) to name the identity.
func EnsureP2PIdentity() (string, error) { return p2pHost.ensurePublicKey() }

// ResetP2PIdentity rotates the process-wide p2p identity: it generates a new
// key, replaces the key file atomically, and stops the shared host so the next
// acquire rebuilds it with the new key. Running p2p consumers are left to the
// caller (RestartP2PRunning in both packages), which must restart them after
// this returns, or they keep a dead host.
func ResetP2PIdentity() (string, error) { return p2pHost.resetIdentity() }

// P2PHostRunning reports whether the shared host is started (a p2p tunnel or
// entrypoint holds a reference). The identity exists either way — see
// EnsureP2PIdentity.
func P2PHostRunning() bool {
	p2pHost.mu.Lock()
	defer p2pHost.mu.Unlock()
	return p2pHost.host != nil && p2pHost.refs > 0
}

// P2PPendingPeers returns the keys that knocked and are on no allowlist,
// newest first.
func P2PPendingPeers() []PendingPeer {
	// Every key any tunnel lists, enabled or disabled: the disabled set is
	// normalized to a subset of the listed one on every write path, so one pass
	// over Peers covers both — and a switched-off peer has a row of its own on
	// the peers page rather than a "requesting" one.
	known := make(map[string]struct{})
	for i, n := 0, Count(); i < n; i++ {
		t := GetIndex(i)
		if t == nil {
			continue
		}
		for _, k := range t.Options().Peers {
			known[k] = struct{}{}
		}
	}

	out := p2pHost.pendingSnapshot()
	kept := out[:0] // same array, filtered in place
	for _, p := range out {
		if _, listed := known[p.Key]; !listed {
			kept = append(kept, p)
		}
	}
	return kept
}

// DismissPendingPeer forgets one knock.
func DismissPendingPeer(key string) { p2pHost.dismissPending(key) }

// warmPeers brings up the relay session for each peer on the running host, so
// a freshly registered allowlist appears in P2PHostStatus (and on the peers
// page) before any traffic. It does not punch: this side answers its peers,
// and a speculative round would fail for a peer that has not engaged yet —
// with a failure that looks the same as a punch that cannot work. A failure is
// the peer's business, so it is logged, never returned. No-op while no host
// runs.
//
// ctx is the action's: each Warm names it in the p2p seam log line, so a peer
// added by a click is traceable to that click.
func (m *p2pHostManager) warmPeers(ctx context.Context, peers []string) {
	m.mu.Lock()
	host := m.host
	m.mu.Unlock()
	if host == nil {
		return
	}
	for _, peer := range peers {
		if err := host.WarmContext(ctx, peer); err != nil {
			if log := logger.Default(); log != nil {
				log.Warnf("p2p: warm peer %s: %v", peer, err)
			}
		}
	}
}

// P2PHostStatus snapshots the shared host's transport counters; zeros when no
// host is running. DirectPeers/DerpPeers say where each peer's traffic goes
// right now, and PunchSuccess/PunchAttempts whether punching works from here —
// the difference between "direct is on" and "direct is actually in use".
func P2PHostStatus() p2p.Status {
	st, _ := P2PHostSnapshot()
	return st
}

// P2PHostSnapshot returns the shared host's status together with whether it is
// a live host: one reading, so a caller cannot pair a status taken from one
// host with the running flag of its replacement.
//
// The pairing is what this exists to prevent. A settings change or an identity
// reset tears the host down and builds another; a caller that reads the status
// and then asks "is a host running?" gets yes for the new host and a snapshot
// from the dead one, and a closed host's zero relay state then reads as an
// outage that never happened.
//
// The host is captured under the manager lock and Status is read outside it —
// Status takes the host's own locks, and holding the manager lock across it
// would order two subsystems' locks for no gain. The host's identity is
// re-checked afterwards instead: a replacement means this snapshot belongs to
// nobody, and ok=false says "ask again", never "the relay is down".
func P2PHostSnapshot() (p2p.Status, bool) {
	p2pHost.mu.Lock()
	host, refs := p2pHost.host, p2pHost.refs
	p2pHost.mu.Unlock()
	if host == nil || refs <= 0 {
		return p2p.Status{}, false
	}
	st := host.Status()
	if afterHostStatusRead != nil {
		afterHostStatusRead()
	}
	p2pHost.mu.Lock()
	current := p2pHost.host == host && p2pHost.refs > 0
	p2pHost.mu.Unlock()
	if !current {
		return p2p.Status{}, false
	}
	return st, true
}

// afterHostStatusRead runs between reading a host's status and re-checking that
// it is still the live host. It exists so a test can interleave the replacement
// this function guards against; nil in production (like identityRename).
var afterHostStatusRead func()

// ensurePublicKey returns the running host's key, or materializes the identity
// when no host is running. The manager lock keeps concurrent callers from
// racing on the key file; no host is started just to read the identity.
func (m *p2pHostManager) ensurePublicKey() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.host != nil {
		return m.host.PublicKey(), nil
	}
	_, pub, err := m.ensureIdentityLocked()
	if err != nil {
		return "", fmt.Errorf("p2p identity: %w", err)
	}
	return pub, nil
}

// resetIdentity replaces the identity file under the manager lock, so a
// concurrent EnsureP2PIdentity cannot read (or build a host with) a key that is
// being replaced, then tears the running host down. References are kept: their
// holders are restarted and will return them.
func (m *p2pHostManager) resetIdentity() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	hexKey, publicKey, err := p2p.GenerateKey()
	if err != nil {
		return "", fmt.Errorf("p2p identity: %w", err)
	}
	path := P2PHostKeyPath()
	if err := writeIdentityFile(path, hexKey); err != nil {
		return "", fmt.Errorf("p2p identity %s: %w", path, err)
	}
	m.teardownLocked()
	return publicKey, nil
}

// ensureIdentityLocked reads the process-wide identity, creating the key file
// on first use. The caller holds m.mu. O_EXCL makes creation atomic across
// processes; if another process wins the race, read back what it wrote (a
// small file write can briefly be observed as empty).
func (m *p2pHostManager) ensureIdentityLocked() (hexKey, publicKey string, err error) {
	path := P2PHostKeyPath()
	hexKey, publicKey, err = readIdentity(path)
	if err == nil {
		return hexKey, publicKey, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", "", fmt.Errorf("p2p identity %s: %w", path, err)
	}

	hexKey, publicKey, err = p2p.GenerateKey()
	if err != nil {
		return "", "", fmt.Errorf("p2p identity: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", "", fmt.Errorf("p2p identity %s: %w", path, err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		// Another process created it between our read and our create.
		return readIdentityEventually(path)
	}
	if err != nil {
		return "", "", fmt.Errorf("p2p identity %s: %w", path, err)
	}
	if _, err := f.WriteString(hexKey + "\n"); err != nil {
		_ = f.Close()
		return "", "", fmt.Errorf("p2p identity %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return "", "", fmt.Errorf("p2p identity %s: %w", path, err)
	}
	return hexKey, publicKey, nil
}

// identityRename is os.Rename in production. The reset's failure path — the
// old identity must survive a write that cannot be committed — is only
// reachable by making the rename fail, and permission tricks do not do that
// when the tests run as root.
var identityRename = os.Rename

// writeIdentityFile replaces path with hexKey atomically: the key file is
// either the old identity or the new one, never missing or half-written. A
// failed write leaves the old file in place.
func writeIdentityFile(path, hexKey string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".host.key-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // gone after a successful rename; cleans up on failure
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.WriteString(hexKey + "\n"); err != nil {
		_ = f.Close()
		return err
	}
	// Flush the data before the rename publishes it: without this a crash
	// between the two can leave host.key naming an empty inode.
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return identityRename(tmp, path)
}

func readIdentity(path string) (hexKey, publicKey string, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	hexKey = strings.TrimSpace(string(b))
	publicKey, err = p2p.PublicKeyFromHex(hexKey)
	if err != nil {
		return "", "", err
	}
	return hexKey, publicKey, nil
}

// readIdentityEventually waits out a concurrent creator's write. The window is
// tiny (one small write), but a reader that lands inside it must not fail.
func readIdentityEventually(path string) (hexKey, publicKey string, err error) {
	for i := 0; i < 20; i++ {
		hexKey, publicKey, err = readIdentity(path)
		if err == nil {
			return hexKey, publicKey, nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return "", "", fmt.Errorf("p2p identity %s: %w", path, err)
}

// acquire starts the host on first use (key + relay + Listen + accept loop) and
// takes a reference. A failed relay connection is not fatal: the engine retries
// in the background, so it is logged, never returned. ctx carries the action id
// the Listen seam call names (Background on a path with no action).
func (m *p2pHostManager) acquire(ctx context.Context) (*endpoint.Endpoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	settings := cfg.Get().Settings
	sig := p2pHostSig(settings)
	// Validate and build the new config before tearing down a live host: a bad
	// saved settings file must fail without leaving consumers without a host.
	var conf *p2p.Config
	if m.host == nil || m.sig != sig {
		var err error
		conf, err = p2pHostConfig(settings, "")
		if err != nil {
			return nil, err
		}
	}
	// Only cancel a pending grace teardown once the config is valid: a failed
	// acquire must leave the zero-ref host on its way out.
	m.cancelTeardownLocked()
	// The host captures its settings when it is built, so a changed relay,
	// STUN or direct path must replace it. A settings update restarts every
	// running consumer (RestartRunning in both packages), so a holder left here
	// is about to re-acquire; refs is left alone — each still gives its
	// reference back.
	if m.host != nil && m.sig != sig {
		m.teardownLocked()
	}
	if m.host == nil {
		hexKey, _, err := m.ensureIdentityLocked()
		if err != nil {
			return nil, fmt.Errorf("p2p identity: %w", err)
		}
		conf.Key = hexKey
		host, err := endpoint.New(conf)
		if err != nil {
			return nil, fmt.Errorf("p2p host: %w", err)
		}
		ln, err := host.ListenContext(ctx)
		if err != nil {
			_ = host.Close()
			return nil, err
		}
		if cerr := host.Connect(); cerr != nil {
			slog.Warn("p2p derp connect", "err", cerr)
		}
		m.host, m.ln, m.sig = host, ln, sig
		go m.acceptLoop(ln)
	}
	m.refs++
	return m.host, nil
}

// p2pHostConfig builds the p2p endpoint config from the saved settings and the
// host identity. The host captures this config, so every field here is a build
// input that p2pHostSig must cover.
func p2pHostConfig(settings *cfg.Settings, hexKey string) (*p2p.Config, error) {
	quicCfg, err := P2PQUICConfig(settings)
	if err != nil {
		return nil, fmt.Errorf("p2p quic config: %w", err)
	}
	timeouts, err := P2PTimeouts(settings)
	if err != nil {
		return nil, fmt.Errorf("p2p timeouts: %w", err)
	}
	var punch *p2p.PunchConfig
	if settings != nil && settings.P2P != nil {
		punch, err = settings.P2P.Punch.P2PConfig()
		if err != nil {
			return nil, fmt.Errorf("p2p punch config: %w", err)
		}
	}
	direct := P2PDirect(settings)
	conf := &p2p.Config{
		Derp:      P2PDerpURL(settings),
		Key:       hexKey,
		Stun:      p2pHostStun(settings),
		Direct:    &direct,
		IPv6:      P2PIPv6(settings),
		Transport: P2PTransport(settings),
		QUIC:      quicCfg,
		Timeouts:  timeouts,
		Punch:     punch,
	}
	conf.TLS = P2PTLSConfig(settings)
	conf.Faults = P2PFaults(settings)
	return conf, nil
}

// teardownLocked stops the host, its accept loop and every peer route, and
// clears the slot so the next acquire rebuilds. The caller holds m.mu and must
// not touch refs: a settings rebuild keeps them, release has already counted
// down to zero.
func (m *p2pHostManager) teardownLocked() {
	m.cancelTeardownLocked()
	if m.ln != nil {
		_ = m.ln.Close()
	}
	if m.host != nil {
		_ = m.host.Close()
	}
	m.host, m.ln, m.sig = nil, nil, ""
	m.pending = nil
	for k, pl := range m.routes {
		pl.close()
		delete(m.routes, k)
	}
	for k, mr := range m.meshRoutes {
		mr.ln.close()
		delete(m.meshRoutes, k)
	}
	m.meshKnown = make(map[string]struct{})
}

// release drops one reference; the last one schedules the host teardown. The
// grace period covers an entrypoint restart, where the replacement acquires the
// same host milliseconds later and must keep the relay registration.
func (m *p2pHostManager) release() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.refs > 0 {
		m.refs--
	}
	if m.refs > 0 || m.host == nil {
		return
	}
	if p2pHostTeardownGrace <= 0 {
		m.teardownLocked()
		return
	}
	m.scheduleTeardownLocked()
}

// scheduleTeardownLocked arms the grace timer once. The callback re-checks the
// refcount: an acquire that raced the timer keeps the host.
func (m *p2pHostManager) scheduleTeardownLocked() {
	if m.teardown != nil {
		return
	}
	m.teardown = time.AfterFunc(p2pHostTeardownGrace, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.teardown = nil
		if m.refs == 0 && m.host != nil {
			m.teardownLocked()
		}
	})
}

// cancelTeardownLocked stops a pending grace teardown. The caller holds m.mu.
func (m *p2pHostManager) cancelTeardownLocked() {
	if m.teardown != nil {
		m.teardown.Stop()
		m.teardown = nil
	}
}

// p2pHostSig is the host's build inputs, so a changed setting is caught on the
// next acquire and the host is rebuilt. It reads the configured values, not the
// probed ones (p2pHostStun probes the relay), so it is side-effect free.
func p2pHostSig(s *cfg.Settings) string {
	if s == nil || s.P2P == nil {
		return ""
	}
	p := s.P2P
	return fmt.Sprintf("derp=%s|stun=%s|direct=%s|ipv6=%s|secure=%s|ca=%s|transport=%s|quic=%s|smux=%s|faults=%s|punch=%s",
		p.Derp, p.Stun, triState(p.Direct), triState(p.IPv6), triState(p.Secure), p.CAFile,
		p.Transport, p2pQUICSig(p.QUIC), p2pSmuxSig(p.Timeouts), p2pFaultsSig(p.Faults),
		p2pPunchSig(p.Punch))
}

// p2pPunchSig renders the punch settings into the host build signature. An
// absent block is an empty component, distinct from an explicit empty block.
func p2pPunchSig(p *cfg.PunchSettings) string {
	if p == nil {
		return ""
	}
	return fmt.Sprintf("mode=%s|after=%d|ports=%d|every=%s|sockets=%d|window=%s|grace=%s",
		p.Mode, p.AfterRounds, p.SprayPorts, p.SprayEvery, p.Sockets, p.SocketWindow, p.SeedGrace)
}

// p2pQUICSig renders the QUIC block into the host build signature so a
// changed MTU, duration or batch size rebuilds the host.
func p2pQUICSig(q *cfg.QUICSettings) string {
	if q == nil {
		return ""
	}
	return fmt.Sprintf("mtu=%d|batch=%d|flush=%s|keep=%s|idle=%s|handshake=%s",
		q.MTU, q.RelayBatchBytes, q.RelayFlush, q.KeepAlive, q.Idle, q.HandshakeTimeout)
}

// p2pSmuxSig renders the exposed smux keepalive into the signature.
func p2pSmuxSig(t *cfg.P2PTimeoutsSettings) string {
	if t == nil || t.Smux == nil {
		return ""
	}
	return fmt.Sprintf("interval=%s|timeout=%s", t.Smux.Interval, t.Smux.Timeout)
}

// p2pFaultsSig renders a faults config as a stable build signature component
// (empty when unset), so a changed knob rebuilds the host the way a changed
// relay or direct path does.
func p2pFaultsSig(f *p2p.FaultsConfig) string {
	if f == nil {
		return ""
	}
	return fmt.Sprintf("dropCtrl=%v|dropData=%v|dropPong=%v|dropDataRate=%g|silenceFor=%s|silenceEvery=%s",
		f.DropCtrl, f.DropData, f.DropPong, f.DropDataRate, f.SilenceFor, f.SilenceEvery)
}

// triState renders an optional bool so a nil (unset, meaning the default) is
// distinguishable from an explicit false.
func triState(p *bool) string {
	switch {
	case p == nil:
		return "nil"
	case *p:
		return "true"
	default:
		return "false"
	}
}

// notePending records a refused knock. It takes the manager's lock itself, so
// callers must not hold it.
func (m *p2pHostManager) notePending(key string) {
	if key == "" {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// A mesh member's knock is not a request to join a p2p tunnel: the key is
	// already known to the shared host, and showing it as pending would send
	// the operator to the wrong page.
	if _, known := m.meshKnown[key]; known {
		return
	}

	now := time.Now()
	if m.pending == nil {
		m.pending = make(map[string]*pendingPeer)
	}
	m.expirePendingLocked(now)

	if p := m.pending[key]; p != nil {
		p.LastSeen, p.Attempts = now, p.Attempts+1
		return
	}
	if len(m.pending) >= p2pPendingMax {
		m.evictOldestPendingLocked()
	}
	m.pending[key] = &pendingPeer{Key: key, FirstSeen: now, LastSeen: now, Attempts: 1}
}

// expirePendingLocked retires the entries whose last knock is past the TTL.
// Lazy on read and on write: a sweeper goroutine would outlive every reason to
// have one.
func (m *p2pHostManager) expirePendingLocked(now time.Time) {
	for key, p := range m.pending {
		if now.Sub(p.LastSeen) > p2pPendingTTL {
			delete(m.pending, key)
		}
	}
}

// evictOldestPendingLocked makes room by dropping the least recently seen
// entry; ties fall to map iteration order, which is fine for a notice list.
func (m *p2pHostManager) evictOldestPendingLocked() {
	var oldest string
	var at time.Time
	for key, p := range m.pending {
		if oldest == "" || p.LastSeen.Before(at) {
			oldest, at = key, p.LastSeen
		}
	}
	delete(m.pending, oldest)
}

// pendingSnapshot copies the refused knocks out, newest first.
func (m *p2pHostManager) pendingSnapshot() []PendingPeer {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.expirePendingLocked(time.Now())

	out := make([]PendingPeer, 0, len(m.pending))
	for _, p := range m.pending {
		out = append(out, PendingPeer{
			Key:       p.Key,
			FirstSeen: p.FirstSeen,
			LastSeen:  p.LastSeen,
			Attempts:  p.Attempts,
		})
	}
	slices.SortFunc(out, func(a, b PendingPeer) int { return b.LastSeen.Compare(a.LastSeen) })
	return out
}

// dismissPending forgets one knock, reporting whether there was one.
func (m *p2pHostManager) dismissPending(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.pending[key]; !ok {
		return false
	}
	delete(m.pending, key)
	return true
}

// MeshRoute is the spoke's low-priority inbound route. It claims only member
// keys no explicit p2p tunnel holds; when an explicit tunnel later claims one,
// the mesh route gives it up rather than making the explicit registration
// fail. It satisfies listener.Listener so the mesh service can serve it.
type MeshRoute struct {
	owner     *p2pHostManager
	ln        *peerListener
	onPreempt func()
}

var _ listener.Listener = (*MeshRoute)(nil)
var _ net.Listener = (*MeshRoute)(nil)

// RegisterMeshRoute creates an empty mesh route. Reconcile fills its claims;
// an empty route accepts nothing and is a valid starting state while the
// first netview has not arrived.
func RegisterMeshRoute(peers []string) (*MeshRoute, error) {
	r := &MeshRoute{
		owner: p2pHost,
		ln:    newPeerListener(nil),
	}
	if _, err := r.Reconcile(peers); err != nil {
		_ = r.ln.Close()
		return nil, err
	}
	return r, nil
}

// SetPreempt installs the callback run when an explicit p2p tunnel takes a key
// this route held. The callback runs outside the host lock; the route has
// already dropped the key, so the manager can drop its direct link and fall
// back to the hub.
func (r *MeshRoute) SetPreempt(fn func()) {
	if r == nil {
		return
	}
	r.owner.mu.Lock()
	r.onPreempt = fn
	r.owner.mu.Unlock()
}

func (r *MeshRoute) preempt() {
	if r == nil || r.owner == nil {
		return
	}
	r.owner.mu.Lock()
	fn := r.onPreempt
	r.owner.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// Reconcile replaces the route's claims with the wanted keys that no explicit
// p2p tunnel holds. It returns the keys actually claimed, so the direct
// manager can tell which members may use a direct inbound stream.
func (r *MeshRoute) Reconcile(peers []string) ([]string, error) {
	if r == nil || r.owner == nil {
		return nil, net.ErrClosed
	}
	return r.owner.reconcileMesh(r, peers), nil
}

// Peers returns the keys this route currently claims.
func (r *MeshRoute) Peers() []string {
	if r == nil || r.ln == nil {
		return nil
	}
	r.ln.mu.Lock()
	defer r.ln.mu.Unlock()
	return append([]string(nil), r.ln.peers...)
}

// Init implements listener.Listener; a mesh route has no metadata.
func (r *MeshRoute) Init(md metadata.Metadata) error { return nil }

func (r *MeshRoute) Accept() (net.Conn, error) { return r.ln.Accept() }
func (r *MeshRoute) Addr() net.Addr            { return r.ln.Addr() }

// Close removes this route's claims and closes its accept queue. The shared
// host stays up for every other route.
func (r *MeshRoute) Close() error {
	if r == nil || r.owner == nil {
		return nil
	}
	r.owner.unregisterMesh(r)
	return r.ln.Close()
}

// reconcileMesh removes the route's old claims, then claims the wanted keys
// that neither an explicit route nor another mesh route holds. meshKnown
// keeps every wanted key, including a preempted one, so a member's direct
// knock never shows up in the p2p pending list.
func (m *p2pHostManager) reconcileMesh(r *MeshRoute, peers []string) []string {
	m.mu.Lock()
	if m.meshRoutes == nil {
		m.meshRoutes = make(map[string]*MeshRoute)
	}
	if m.meshKnown == nil {
		m.meshKnown = make(map[string]struct{})
	}
	want := make(map[string]struct{}, len(peers))
	claimed := make([]string, 0, len(peers))
	for _, p := range peers {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, dup := want[p]; dup {
			continue
		}
		want[p] = struct{}{}
	}
	// Drop the keys this route used to own that are no longer wanted.
	for p, cur := range m.meshRoutes {
		if cur != r {
			continue
		}
		if _, keep := want[p]; !keep {
			delete(m.meshRoutes, p)
		}
	}
	for p := range want {
		m.meshKnown[p] = struct{}{}
		if _, explicit := m.routes[p]; explicit {
			continue
		}
		if cur, ok := m.meshRoutes[p]; ok && cur != r {
			continue
		}
		m.meshRoutes[p] = r
		claimed = append(claimed, p)
	}
	r.ln.setPeers(claimed)
	m.mu.Unlock()
	return claimed
}

// unregisterMesh drops every claim still owned by r; a stale close cannot
// remove a successor's route.
func (m *p2pHostManager) unregisterMesh(r *MeshRoute) {
	m.mu.Lock()
	owned := make(map[string]struct{})
	for p, cur := range m.meshRoutes {
		if cur == r {
			delete(m.meshRoutes, p)
			owned[p] = struct{}{}
		}
	}
	for p := range owned {
		if _, explicit := m.routes[p]; !explicit {
			delete(m.meshKnown, p)
		}
	}
	m.mu.Unlock()
	r.ln.setPeers(nil)
}

// register routes inbound streams from every peer in the list to the returned
// listener. It is all-or-nothing: a peer key already claimed by another tunnel
// (or listed twice) rolls back the peers this call added and fails naming the
// peer. An empty list is valid — the listener accepts nothing.
func (m *p2pHostManager) register(peers []string) (net.Listener, error) {
	pl := newPeerListener(peers)
	if err := m.reconcile(pl, peers); err != nil {
		return nil, err
	}
	return pl, nil
}

// reconcile makes ln the route for exactly peers: it claims the missing keys
// and drops the ones ln no longer serves, in one step. All-or-nothing — a key
// another tunnel holds fails the whole change and leaves the table (and ln's
// routes) untouched, so a rejected allowlist cannot half-apply.
func (m *p2pHostManager) reconcile(ln *peerListener, peers []string) error {
	m.mu.Lock()

	want := make(map[string]struct{}, len(peers))
	for _, p := range peers {
		if cur, ok := m.routes[p]; ok && cur != ln {
			m.mu.Unlock()
			return fmt.Errorf("peer %s is already used by another p2p tunnel", p)
		}
		want[p] = struct{}{}
	}

	// An explicit p2p tunnel always wins. Drop the key from any mesh route
	// first, then remember to tell those routes once the lock is released.
	affected := make(map[*MeshRoute]struct{})
	for p := range want {
		if mr := m.meshRoutes[p]; mr != nil {
			delete(m.meshRoutes, p)
			affected[mr] = struct{}{}
		}
	}
	for p := range want {
		m.routes[p] = ln
	}
	for p, l := range m.routes {
		if l != ln {
			continue
		}
		if _, keep := want[p]; !keep {
			delete(m.routes, p)
		}
	}
	// Update the affected mesh listeners while the manager lock still makes
	// the map authoritative; otherwise a concurrent Reconcile could put a
	// preempted key back into the listener after this function removed it.
	for mr := range affected {
		keep := make([]string, 0)
		for p, cur := range m.meshRoutes {
			if cur == mr {
				keep = append(keep, p)
			}
		}
		mr.ln.setPeers(keep)
	}
	m.mu.Unlock()

	ln.setPeers(peers)
	for mr := range affected {
		mr.preempt()
	}
	return nil
}

// unregister drops every peer route ln still owns, so a stale unregister (a
// replaced tunnel's) cannot remove a live route. The listener is closed once,
// when at least one route was removed.
func (m *p2pHostManager) unregister(ln net.Listener) {
	pl, _ := ln.(*peerListener)
	if pl == nil {
		return
	}
	m.mu.Lock()
	owned := false
	for p, l := range m.routes {
		if l == pl {
			delete(m.routes, p)
			owned = true
		}
	}
	m.mu.Unlock()
	if owned {
		_ = pl.Close()
	}
}

// PublicKey returns the host's base64 key, or "" while the host is not running.
func (m *p2pHostManager) PublicKey() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.host == nil {
		return ""
	}
	return m.host.PublicKey()
}

func (m *p2pHostManager) acceptLoop(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		m.dispatch(conn)
	}
}

// dispatch routes one inbound conn by its remote address (the peer key); an
// unregistered peer is closed (explicit allowlist, no fallback).
func (m *p2pHostManager) dispatch(conn net.Conn) {
	peer := peerOf(conn)
	m.mu.Lock()
	pl := m.routes[peer]
	mr := m.meshRoutes[peer]
	m.mu.Unlock()
	if pl == nil && mr == nil {
		slog.Warn("p2p inbound stream from unregistered peer: closed", "peer", peer)
		// The key is the whole of what a knock tells us: a p2p stream carries
		// no destination, so which tunnel it wanted is unknowable here.
		m.notePending(peer)
		_ = conn.Close()
		return
	}
	if pl == nil {
		// Mesh routes carry raw tun datagrams; there is no control channel to
		// demux, and reading one would consume the first device packet.
		mr.ln.deliver(conn)
		return
	}
	// A route whose tunnel serves a control channel demuxes its byte streams
	// first (see demuxControlStream); a route that serves none never reads a
	// stream before delivering it.
	if ch := pl.controlHub(); ch != nil {
		var claimed bool
		conn, claimed = demuxControlStream(ch, peer, conn)
		if claimed {
			return
		}
	}
	pl.deliver(conn)
}

// demuxControlStream decides whether one inbound byte stream belongs to the
// control channel of the hub serving this peer, and hands it there when it
// does. It returns the conn to deliver and whether it was claimed; a conn that
// was not claimed comes back exactly as it arrived, except that a stream the
// peek read bytes off is wrapped in a replayConn that puts them back.
//
// The order is the whole design, and each step is there for a reason:
//
//   - A datagram conn is a tun link. p2p marks those with "p2p.network" and
//     hands them over as a net.PacketConn, so the shape alone names them, and
//     reading one would take the first device packet off a spoke's stream.
//     This is why the demux never costs the tun path anything.
//   - A byte stream is asked to announce itself: consumeControlMagic reads the
//     magic under a short deadline. A stream that matches is a spoke opening
//     its control channel. A stream that does not — a tun link whose
//     datagram shape was lost somewhere, or a stream that has not spoken yet —
//     is delivered to the service with the bytes it did send replayed in
//     front (see replayConn), so nothing it arrived with is lost.
//
// The peer key is not consulted first: a spoke's control stream may arrive
// before its tun stream is accepted, and gating the demux on a registration
// would push that stream into the tun handler as garbage.
func demuxControlStream(ch *controlHub, peer string, conn net.Conn) (net.Conn, bool) {
	if _, ok := conn.(net.PacketConn); ok {
		return conn, false
	}
	prefix, ok := consumeControlMagic(conn)
	if ok {
		ch.deliver(peer, conn)
		return conn, true
	}
	if len(prefix) > 0 {
		conn = &replayConn{Conn: conn, prefix: prefix}
	}
	return conn, false
}

// replayConn is a conn whose first reads are served from bytes already taken
// off it. dispatch peeks at a byte stream to learn whether it is a control
// channel, and a stream that is not one keeps the bytes the peek read: they
// are the spokes's first frames, and dropping them would corrupt the first
// packet on what turns out to be its tun stream. Everything else is the
// underlying conn's, untouched.
type replayConn struct {
	net.Conn
	prefix []byte
}

func (c *replayConn) Read(b []byte) (int, error) {
	if len(c.prefix) > 0 {
		n := copy(b, c.prefix)
		c.prefix = c.prefix[n:]
		return n, nil
	}
	return c.Conn.Read(b)
}

// peerOf reports the dialing peer's key: the p2p listener carries it in the
// conn's remote address.
func peerOf(conn net.Conn) string {
	if a := conn.RemoteAddr(); a != nil {
		return a.String()
	}
	return ""
}

// peerListener is one tunnel's route — a bounded queue shared by every peer in
// the tunnel's allowlist, lossy on overflow — exposed as a net.Listener for a
// gost service.
type peerListener struct {
	peers  []string
	ch     chan net.Conn
	closed chan struct{}
	once   sync.Once

	// control is the control channel of the hub whose spokes this route
	// serves, and nil for a plain p2p tunnel. It is why dispatch demuxes:
	// every spoke's control stream arrives on this route, keyed by the same
	// peer key as its tun stream.
	control atomic.Pointer[controlHub]

	// stats is the service's stats object; accepted conns count into it, the
	// way x listeners count via stats.WrapListener.
	stats stats.Stats

	// peers' counters, one stats object per peer key: who is connected and how
	// much they moved, without the service-wide totals.
	mu      sync.Mutex
	traffic map[string]stats.Stats
}

// peerStat returns the per-peer counters for a key, creating them on first use.
func (l *peerListener) peerStat(peer string) stats.Stats {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.traffic == nil {
		l.traffic = make(map[string]stats.Stats)
	}
	s := l.traffic[peer]
	if s == nil {
		s = xstats.NewStats(false)
		l.traffic[peer] = s
	}
	return s
}

// peerTraffic returns the per-peer counters; stats objects are safe to read
// concurrently, so what is copied out lives on.
func (l *peerListener) peerTraffic() map[string]stats.Stats {
	l.mu.Lock()
	defer l.mu.Unlock()

	out := make(map[string]stats.Stats, len(l.traffic))
	for p, s := range l.traffic {
		out[p] = s
	}
	return out
}

// setStats attaches the serving service's stats to the route. It must be
// called before the service starts accepting; nil leaves conns unwrapped.
func (l *peerListener) setStats(s stats.Stats) { l.stats = s }

// setControl attaches the hub's control channel to the route, so dispatch can
// tell a control stream from a tun stream. It must be called before the
// service starts accepting: a route that serves none never reads a stream
// before delivering it, and a hub whose route already delivers is a race
// between the demux and the service.
//
// It is a pointer rather than a field because the hub is built after the route
// it serves, and it is stored atomically because dispatch reads it on the
// host's accept loop for every inbound stream.
func (l *peerListener) setControl(ch *controlHub) { l.control.Store(ch) }

// controlHub is the control channel this route serves, or nil for a plain p2p
// tunnel.
func (l *peerListener) controlHub() *controlHub { return l.control.Load() }

func newPeerListener(peers []string) *peerListener {
	return &peerListener{peers: peers, ch: make(chan net.Conn, p2pBacklog), closed: make(chan struct{})}
}

func (l *peerListener) deliver(conn net.Conn) {
	peer := peerOf(conn)
	// Each stream carries its peer's counters: closing it — by the service, or
	// by the route's drain — retires the peer exactly once.
	c := wrapConnStats(conn, l.peerStat(peer))
	select {
	case l.ch <- c:
	case <-l.closed:
		_ = c.Close()
	default:
		slog.Warn("p2p inbound stream dropped (backlog full)", "peer", peer)
		_ = c.Close()
	}
}

// wrapConnStats counts a conn's bytes and conn count into pStats, keeping the
// datagram shape a udp tunnel's conn must keep: x's WrapConn returns a
// byte-stream conn, which would hide net.PacketConn from the handler that tells
// udp by it. nil stats leaves the conn unwrapped, like WrapConn does.
func wrapConnStats(c net.Conn, pStats stats.Stats) net.Conn {
	if pStats == nil {
		return c
	}
	if _, ok := c.(net.PacketConn); ok {
		pStats.Add(stats.KindTotalConns, 1)
		pStats.Add(stats.KindCurrentConns, 1)
		return &statsPacketConn{Conn: c, stats: pStats}
	}
	return stats_wrapper.WrapConn(c, pStats)
}

// statsPacketConn is the udp counterpart of x's stats conn wrapper: the route
// and the service take a net.Conn, while the handler tells a udp tunnel by
// net.PacketConn, so this keeps both shapes (net.Conn's methods plus the
// datagram pair). Bytes and the conn count go to the given counters.
type statsPacketConn struct {
	net.Conn
	stats stats.Stats

	closeOnce sync.Once
}

func (c *statsPacketConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.stats.Add(stats.KindInputBytes, int64(n))
	return n, err
}

func (c *statsPacketConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	c.stats.Add(stats.KindOutputBytes, int64(n))
	return n, err
}

func (c *statsPacketConn) ReadFrom(b []byte) (int, net.Addr, error) {
	n, err := c.Read(b)
	return n, c.RemoteAddr(), err
}

func (c *statsPacketConn) WriteTo(b []byte, _ net.Addr) (int, error) { return c.Write(b) }

// Close retires the conn count once, then closes the underlying conn.
func (c *statsPacketConn) Close() error {
	c.closeOnce.Do(func() {
		c.stats.Add(stats.KindCurrentConns, -1)
	})
	return c.Conn.Close()
}

func (l *peerListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return wrapConnStats(c, l.stats), nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

// Init implements the gost listener.Listener contract: a peer route is a
// queue, not a socket, so there is nothing to configure.
func (l *peerListener) Init(md metadata.Metadata) error { return nil }

func (l *peerListener) close() {
	l.once.Do(func() {
		close(l.closed)
		for {
			select {
			case c := <-l.ch:
				_ = c.Close()
			default:
				return
			}
		}
	})
}

func (l *peerListener) Close() error { l.close(); return nil }

// Addr is the route's allowlist (comma-joined): the route's identity, not a
// socket.
func (l *peerListener) Addr() net.Addr {
	l.mu.Lock()
	peers := append([]string(nil), l.peers...)
	l.mu.Unlock()
	return peerRouteAddr(strings.Join(peers, ","))
}

// setPeers swaps the route's peer list (the tunnel's allowlist changed without
// a restart). A dropped peer's counters go with it, so a key that comes back
// starts from zero.
func (l *peerListener) setPeers(peers []string) {
	l.mu.Lock()
	keep := make(map[string]struct{}, len(peers))
	for _, p := range peers {
		keep[p] = struct{}{}
	}
	for p := range l.traffic {
		if _, ok := keep[p]; !ok {
			delete(l.traffic, p)
		}
	}
	l.peers = append([]string(nil), peers...)
	l.mu.Unlock()
}

type peerRouteAddr string

func (a peerRouteAddr) Network() string { return "p2p" }
func (a peerRouteAddr) String() string  { return string(a) }

// TestP2PRelay dials the relay the way a host would, so the settings page can
// verify connectivity before saving. An empty derp tests the configured relay,
// falling back to the public default; secure/caFile mirror Config.TLS. The key
// is ephemeral: a probe must not touch (or depend on) the host identity. It
// returns the resolved relay URL and how long the connection took.
func TestP2PRelay(derp string, secure *bool, caFile string) (string, time.Duration, error) {
	settings := cfg.Get().Settings
	if derp == "" {
		derp = P2PDerpURL(settings)
	}
	if derp == "" {
		return "", 0, errors.New("no relay configured")
	}

	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		return derp, 0, err
	}
	direct := false
	host, err := endpoint.New(&p2p.Config{
		Derp:   derp,
		Key:    hex.EncodeToString(key[:]),
		Direct: &direct,
		TLS:    &p2p.TLSConfig{Secure: secure, CAFile: caFile},
	})
	if err != nil {
		return derp, 0, err
	}
	defer func() { _ = host.Close() }()

	start := time.Now()
	if err := host.Connect(); err != nil {
		return derp, 0, err
	}
	return derp, time.Since(start), nil
}

// p2pHostStun returns the STUN server to build the p2p host with. An explicit
// settings.p2p.stun is used as given — the settings page can test it, and a
// server that is down now may come back — while a *derived* one (P2PStunAddr)
// is used only if it answers: the public relay serves no STUN, and handing
// that guess over would leave every punch, and with it the first stream of
// every peer, waiting on a server that never replies.
func p2pHostStun(settings *cfg.Settings) string {
	if settings != nil && settings.P2P != nil && settings.P2P.Stun != "" {
		return settings.P2P.Stun
	}
	if !P2PDirect(settings) {
		return "" // relay-only: nothing to probe for
	}
	addr := P2PStunAddr(settings)
	if addr == "" {
		return ""
	}
	if !stunAnswers(addr) {
		// Say so: the address was a guess from the relay, and a silent guess
		// would leave a user wondering why direct never comes up.
		slog.Warn("p2p: derived STUN does not answer, direct (IPv4) stays off; set settings.p2p.stun to enable it", "stun", addr)
		event.Global(event.LevelWarn, "STUN %s does not answer: direct (IPv4) stays off", addr)
		return ""
	}
	return addr
}

// stunAnswers probes addr once. The budget is short on purpose: a STUN server
// answers in milliseconds when it answers at all, and this runs on the way to
// a host that is about to serve traffic.
func stunAnswers(addr string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	_, err := endpoint.StunLookup(ctx, addr)
	return err == nil
}

// TestP2PStun probes the STUN server the direct path would use, so the settings
// page can verify it before saving. An empty stun tests the configured (or
// derived) one, the way TestP2PRelay treats its relay. It returns the address
// probed, the public mapping the server reported, and the round trip.
func TestP2PStun(stun string) (string, string, time.Duration, error) {
	if stun == "" {
		stun = P2PStunAddr(cfg.Get().Settings)
	}
	if stun == "" {
		return "", "", 0, errors.New("no STUN server configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	start := time.Now()
	mapped, err := endpoint.StunLookup(ctx, stun)
	if err != nil {
		return stun, "", 0, err
	}
	return stun, mapped.String(), time.Since(start), nil
}
