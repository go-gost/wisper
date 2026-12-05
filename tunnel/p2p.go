package tunnel

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-gost/core/chain"
	"github.com/go-gost/core/handler"
	"github.com/go-gost/core/logger"
	"github.com/go-gost/core/observer/stats"
	"github.com/go-gost/core/service"
	"github.com/go-gost/p2p"
	cfg "github.com/go-gost/wisper/config"
	xchain "github.com/go-gost/x/chain"
	"github.com/go-gost/x/handler/forward/local"
	"github.com/go-gost/x/hop"
	xlogger "github.com/go-gost/x/logger"
	mdx "github.com/go-gost/x/metadata"
	xstats "github.com/go-gost/x/observer/stats"
	xservice "github.com/go-gost/x/service"
	"github.com/google/uuid"
)

// A p2p tunnel is exactly what the per-peer stats consumers look for.
var (
	_ PeerStatsReporter = (*p2pTunnel)(nil)
	_ PeerStatsUpdater  = (*p2pTunnel)(nil)
	_ PeerSetter        = (*p2pTunnel)(nil)
)

// PeerSetter is implemented by a tunnel whose inbound allowlist can change
// without a restart. disabled names the allowlisted keys that are switched off:
// they keep their place in the list but are given no route. ctx carries the
// action id of the save, so the warm-up it triggers is named in the p2p log.
type PeerSetter interface {
	SetPeers(ctx context.Context, peers []string, aliases map[string]string, disabled []string) error
}

// PeerIPSetter is implemented by a tunnel that allocates device addresses to
// its peers. A p2p tunnel does not: it has no device network to allocate from.
type PeerIPSetter interface {
	SetPeerIPs(ctx context.Context, peerIPs map[string]string) error
}

// p2pTunnel exposes a local service to peers over the process-wide p2p host:
// the peer dials the host by its base64 public key through the DERP relay, the
// manager routes the inbound stream to this tunnel's peer route, and a
// standard gost service serves it, so stats come from the service stack.
type p2pTunnel struct {
	opts          Options
	favorite      atomic.Bool
	stats         cfg.ServiceStats
	statsBaseline cfg.ServiceStats

	forward service.Service
	ln      net.Listener // the peer route, held for teardown
	cclose  chan struct{}

	// peerStats is the last per-peer snapshot the stats task took, with rates;
	// peerStatsAt times the window those rates average over.
	peerStats   []PeerStat
	peerStatsAt time.Time

	err error
	mu  sync.RWMutex
}

// NewP2PTunnel creates a private p2p tunnel.
func NewP2PTunnel(opts ...Option) Tunnel {
	var options Options
	for _, opt := range opts {
		opt(&options)
	}
	if options.ID == "" {
		options.ID = uuid.NewString()
	}
	if options.Endpoint == "" {
		options.Endpoint = "localhost:8080"
	}
	if options.Name == "" {
		options.Name = "p2p-" + options.ID
		if len(options.ID) > 8 {
			options.Name = "p2p-" + options.ID[:8]
		}
	}
	if options.CreatedAt.IsZero() {
		options.CreatedAt = time.Now()
	}
	return &p2pTunnel{opts: options, cclose: make(chan struct{})}
}

func (s *p2pTunnel) ID() string       { return s.opts.ID }
func (s *p2pTunnel) Type() string     { return P2PTunnel }
func (s *p2pTunnel) Name() string     { return s.opts.Name }
func (s *p2pTunnel) Endpoint() string { return s.opts.Endpoint }
func (s *p2pTunnel) Options() Options {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.opts
}
func (s *p2pTunnel) Favorite(b bool)  { s.favorite.Store(b) }
func (s *p2pTunnel) IsFavorite() bool { return s.favorite.Load() }

func (s *p2pTunnel) Stats() cfg.ServiceStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.stats
}

func (s *p2pTunnel) SetStats(stats cfg.ServiceStats) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stats = stats
}

func (s *p2pTunnel) StatsBaseline() cfg.ServiceStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.statsBaseline
}

func (s *p2pTunnel) SetStatsBaseline(b cfg.ServiceStats) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statsBaseline = b
}

// Entrypoint is the value the tunnel page shows: the allowlist, "this link's
// other ends" (comma-joined). This host's own identity is process-wide — see
// EnsureP2PIdentity and the settings page.
func (s *p2pTunnel) Entrypoint() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return strings.Join(s.opts.Peers, ", ")
}

// Status is the underlying gost service's status (state and live stats).
func (s *p2pTunnel) Status() *xservice.Status {
	s.mu.RLock()
	forward := s.forward
	s.mu.RUnlock()

	if ss, _ := forward.(ServiceStatus); ss != nil {
		return ss.Status()
	}
	return nil
}

// p2pLog returns the process default logger, or a discarding one when none is
// set (unit tests run without config.Init).
func p2pLog() logger.Logger {
	if log := logger.Default(); log != nil {
		return log
	}
	return xlogger.NewLogger(xlogger.OutputOption(io.Discard))
}

// P2PKeyPath is the legacy per-tunnel key file: <config dir>/p2p/<id>.key (hex,
// 0600). The p2p identity is process-wide now (P2PHostKeyPath); this only
// locates files left by older versions so they can be cleaned up.
func P2PKeyPath(id string) string {
	return filepath.Join(cfg.Dir(), "p2p", id+".key")
}

// RemoveP2PKey deletes a legacy per-tunnel key file; called by the API's
// delete handlers so files left by older versions do not pile up.
func RemoveP2PKey(id string) error {
	if err := os.Remove(P2PKeyPath(id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ValidPeerKey reports whether k is a base64 (raw URL) 32-byte curve25519
// public key — the only shape a p2p allowlist entry can match. An entry that is
// not a key is a silent no-op route (nothing ever matches it), so the API
// rejects one up front.
func ValidPeerKey(k string) bool {
	b, err := base64.RawURLEncoding.DecodeString(k)
	return err == nil && len(b) == 32
}

// P2PDerpURL returns the configured DERP relay, falling back to the public
// gost.run relay — the same read-time-default pattern as GetServerName.
func P2PDerpURL(s *cfg.Settings) string {
	if s != nil && s.P2P != nil && s.P2P.Derp != "" {
		return s.P2P.Derp
	}
	return defaultP2PDerp
}

// P2PStunAddr returns the STUN server for the IPv4 direct path. An explicit
// settings.p2p.stun wins; otherwise it is the relay's host on the standard STUN
// port, since a derper serves STUN from the same host (unless it was started
// with -stun=false). Empty when the relay cannot be parsed — the direct path
// then has only IPv6 to work with.
func P2PStunAddr(s *cfg.Settings) string {
	if s != nil && s.P2P != nil && s.P2P.Stun != "" {
		return s.P2P.Stun
	}
	u, err := url.Parse(P2PDerpURL(s))
	if err != nil || u.Hostname() == "" {
		return ""
	}
	return net.JoinHostPort(u.Hostname(), "3478")
}

// P2PDirect reports whether the direct (hole-punched) path is enabled. A
// missing setting means on, matching p2p's own default.
func P2PDirect(s *cfg.Settings) bool {
	return s == nil || s.P2P == nil || s.P2P.Direct == nil || *s.P2P.Direct
}

// P2PIPv6 reports whether the IPv6 direct-path family is enabled. A missing
// setting means off, matching p2p's opt-in default.
func P2PIPv6(s *cfg.Settings) bool {
	return s != nil && s.P2P != nil && s.P2P.IPv6 != nil && *s.P2P.IPv6
}

// P2PTLSConfig returns the relay TLS options, or nil to keep p2p's defaults
// (verify against the system roots) when settings.p2p is unset.
func P2PTLSConfig(s *cfg.Settings) *p2p.TLSConfig {
	if s == nil || s.P2P == nil {
		return nil
	}
	if s.P2P.Secure == nil && s.P2P.CAFile == "" {
		return nil
	}
	return &p2p.TLSConfig{Secure: s.P2P.Secure, CAFile: s.P2P.CAFile}
}

// P2PFaults returns the fault-injection knobs for the shared host, or nil
// (everything off) when settings.p2p.faults is unset. The value is read
// directly, not copied: the config update path hands over a freshly decoded
// p2p.FaultsConfig, so no one mutates it after it is set.
func P2PFaults(s *cfg.Settings) *p2p.FaultsConfig {
	if s == nil || s.P2P == nil {
		return nil
	}
	return s.P2P.Faults
}

// QUIC defaults and limits. The keepalive/idle values are wisper's mobile
// power defaults, not p2p's library defaults (5s/15s): P2PQUICConfig always
// passes them explicitly. The limits mirror p2p so validation here rejects the
// same combinations p2p would reject when it builds the host.
const (
	defaultQUICKeepAlive         = 15 * time.Second
	defaultQUICIdle              = 45 * time.Second
	maxQUICRelayBatchBytes       = 64 * 1024
	minQUICMTU                   = 1200
	defaultSmuxKeepAliveInterval = 3 * time.Second
	defaultSmuxKeepAliveTimeout  = 15 * time.Second
)

// P2PTransport returns the configured data plane: "kcp" when unset, otherwise
// the configured value (p2p validates unknown values and rejects them).
func P2PTransport(s *cfg.Settings) string {
	if s == nil || s.P2P == nil || strings.TrimSpace(s.P2P.Transport) == "" {
		return "kcp"
	}
	return strings.TrimSpace(s.P2P.Transport)
}

// P2PQUICConfig converts the UI's string-valued QUIC block into the p2p form.
// The keepalive and idle timeout are always explicit, even when the block is
// absent: wisper's shipped defaults (15s/45s) are a mobile power choice, while
// p2p's own defaults (5s/15s) stay what gost and other library users get.
// Fields the user set override these; zero/blank keeps the default. Validation
// mirrors p2p's documented limits so an invalid save fails before it can break
// the next host build.
func P2PQUICConfig(s *cfg.Settings) (*p2p.QUICConfig, error) {
	conf := &p2p.QUICConfig{
		KeepAlive: defaultQUICKeepAlive,
		Idle:      defaultQUICIdle,
	}
	if s != nil && s.P2P != nil && s.P2P.QUIC != nil {
		q := s.P2P.QUIC
		conf.MTU = q.MTU
		conf.RelayBatchBytes = q.RelayBatchBytes
		var err error
		if conf.RelayFlush, err = parseOptionalDuration(q.RelayFlush); err != nil {
			return nil, fmt.Errorf("quic relay_flush: %w", err)
		}
		keepAlive, err := parseOptionalDuration(q.KeepAlive)
		if err != nil {
			return nil, fmt.Errorf("quic keep_alive: %w", err)
		}
		if keepAlive != 0 {
			conf.KeepAlive = keepAlive
		}
		idle, err := parseOptionalDuration(q.Idle)
		if err != nil {
			return nil, fmt.Errorf("quic idle: %w", err)
		}
		if idle != 0 {
			conf.Idle = idle
		}
		if conf.HandshakeTimeout, err = parseOptionalDuration(q.HandshakeTimeout); err != nil {
			return nil, fmt.Errorf("quic handshake_timeout: %w", err)
		}
	}

	if conf.MTU != 0 && conf.MTU < minQUICMTU {
		return nil, fmt.Errorf("quic mtu %d must be at least %d", conf.MTU, minQUICMTU)
	}
	if conf.RelayBatchBytes < 0 || conf.RelayBatchBytes > maxQUICRelayBatchBytes {
		return nil, fmt.Errorf("quic relay_batch_bytes %d must be in [0, %d]", conf.RelayBatchBytes, maxQUICRelayBatchBytes)
	}
	if conf.RelayFlush < 0 {
		return nil, errors.New("quic relay_flush must be positive")
	}
	if conf.KeepAlive < 0 {
		return nil, errors.New("quic keep_alive must be positive")
	}
	if conf.Idle < 0 {
		return nil, errors.New("quic idle must be positive")
	}
	if conf.Idle <= conf.KeepAlive {
		return nil, fmt.Errorf("quic idle (%s) must exceed keep_alive (%s)", conf.Idle, conf.KeepAlive)
	}
	if conf.HandshakeTimeout < 0 {
		return nil, errors.New("quic handshake_timeout must be positive")
	}
	return conf, nil
}

// P2PTimeouts converts the exposed smux keepalive into p2p's timeouts block.
// It always returns explicit values, even when the block is unset: p2p's
// applyTimeouts treats zero as "keep the process's current value", so returning
// nil after the user cleared a custom value would leave that custom value
// sticky for the rest of the process. Blank fields resolve to the shipped
// defaults (3s/15s), which is also what the UI shows as placeholders.
func P2PTimeouts(s *cfg.Settings) (*p2p.TimeoutsConfig, error) {
	interval := time.Duration(0)
	timeout := time.Duration(0)
	if s != nil && s.P2P != nil && s.P2P.Timeouts != nil && s.P2P.Timeouts.Smux != nil {
		var err error
		if interval, err = parseOptionalDuration(s.P2P.Timeouts.Smux.Interval); err != nil {
			return nil, fmt.Errorf("timeouts.smux.interval: %w", err)
		}
		if timeout, err = parseOptionalDuration(s.P2P.Timeouts.Smux.Timeout); err != nil {
			return nil, fmt.Errorf("timeouts.smux.timeout: %w", err)
		}
	}
	if interval < 0 {
		return nil, errors.New("timeouts.smux.interval must be positive")
	}
	if timeout < 0 {
		return nil, errors.New("timeouts.smux.timeout must be positive")
	}
	if interval == 0 {
		interval = defaultSmuxKeepAliveInterval
	}
	if timeout == 0 {
		timeout = defaultSmuxKeepAliveTimeout
	}
	if timeout < 2*interval {
		return nil, fmt.Errorf("timeouts.smux.timeout (%s) must be at least 2x interval (%s)", timeout, interval)
	}
	return &p2p.TimeoutsConfig{Smux: &p2p.SmuxTimeouts{
		Interval: interval,
		Timeout:  timeout,
	}}, nil
}

// parseOptionalDuration parses a settings duration; an empty string means
// "unset" (zero) and a negative value is rejected by the caller.
func parseOptionalDuration(v string) (time.Duration, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, err
	}
	return d, nil
}

// Run joins the process-wide p2p host, claims this tunnel's peer routes on it
// and serves them with a standard gost service forwarding to Endpoint. Peers
// is an allowlist, not a requirement: an empty list runs the tunnel, it just
// never receives a stream.
func (s *p2pTunnel) Run() error { return s.RunContext(context.Background()) }

// RunContext is Run carrying the caller's action id: the host acquisition
// (Listen) and every peer warm-up name it in their p2p seam log lines, so a
// start that came from the UI can be joined with the p2p work it set in motion.
// Run is this with no action, for the config-load and restart paths.
func (s *p2pTunnel) RunContext(ctx context.Context) (err error) {
	if s.IsClosed() {
		return ErrTunnelClosed
	}
	defer func() {
		if err != nil {
			s.setErr(err)
		}
	}()

	// The manager owns the host (identity, DERP connection, accept loop); this
	// tunnel holds one reference and its routes on it.
	if _, err = p2pHost.acquire(ctx); err != nil {
		return
	}
	// A disabled peer keeps its place in the allowlist but gets no route.
	enabled := enabledPeers(s.opts.Peers, s.opts.PeerDisabled)
	ln, err := p2pHost.register(enabled)
	if err != nil {
		p2pHost.release()
		return
	}
	// register hands the route back as a net.Listener; it is always a
	// *peerListener, the gost listener the service needs.
	peerLn := ln.(*peerListener)

	log := p2pLog().WithFields(map[string]any{
		"kind":    "service",
		"service": s.opts.Name,
	})

	// Warm every allowlisted peer: the paths are then being arranged (and each
	// peer's state is visible on the peers page) from the start, instead of
	// only once a peer dials in — which, for the reverse direction, may be
	// never until traffic.
	if err == nil {
		p2pHost.warmPeers(ctx, enabled)
	}

	// Stats carry over across a restart, like the other tunnel types.
	pStats := xstats.NewStats(false)
	{
		prev := s.Stats()
		pStats.Add(stats.KindInputBytes, int64(prev.InputBytes))
		pStats.Add(stats.KindOutputBytes, int64(prev.OutputBytes))
		pStats.Add(stats.KindTotalConns, int64(prev.TotalConns))
		pStats.Add(stats.KindTotalErrs, int64(prev.TotalErrs))
	}
	// The route is a plain listener, not an x listener, so it does not wrap
	// accepted conns itself: hand it the stats the service reports.
	peerLn.setStats(pStats)

	// Every inbound stream is forwarded straight to the backend endpoint: no
	// chain, the peer's stream is the whole path (the entrypoint wiring minus
	// the chain).
	h := local.NewHandler(
		handler.RouterOption(xchain.NewRouter(chain.LoggerRouterOption(log))),
		handler.LoggerOption(log),
	)
	if err = h.Init(mdx.NewMetadata(nil)); err != nil {
		p2pHost.unregister(ln)
		p2pHost.release()
		return
	}
	if fwd, ok := h.(handler.Forwarder); ok {
		fwd.Forward(hop.NewHop(
			hop.NodeOption(chain.NewNode(s.opts.Name, s.opts.Endpoint)),
			hop.LoggerOption(log),
		))
	}
	forward := xservice.NewService(s.opts.Name, peerLn, h,
		xservice.LoggerOption(log),
		xservice.StatsOption(pStats),
	)

	s.mu.Lock()
	s.forward, s.ln = forward, ln
	s.mu.Unlock()

	go func() {
		serveErr := forward.Serve()
		if CleanStop(serveErr) {
			log.Info("p2p tunnel stopped")
			s.setErr(nil)
		} else {
			log.Errorf("p2p tunnel stopped with error: %v", serveErr)
			s.setErr(serveErr)
		}
	}()

	return nil
}

// normalizePeerAliases fills in a display name for every allowlisted key:
// known aliases are kept, a key without one gets a random one, and aliases of
// keys no longer listed are dropped. Nil means no peers, hence no aliases.
func NormalizePeerAliases(peers []string, known map[string]string) map[string]string {
	if len(peers) == 0 {
		return nil
	}

	used := make(map[string]bool, len(peers))
	aliases := make(map[string]string, len(peers))
	for _, p := range peers {
		if a := known[p]; a != "" {
			aliases[p] = a
			used[a] = true
		}
	}
	for _, p := range peers {
		if aliases[p] != "" {
			continue
		}
		a := randomPeerAlias(used)
		aliases[p] = a
		used[a] = true
	}
	return aliases
}

// NormalizePeerDisabled keeps only the disabled keys that are still listed, so
// a key removed from the allowlist cannot linger in the config as a disabled
// entry (and come back switched off if it is added again). Nil when nothing is
// disabled.
func NormalizePeerDisabled(peers []string, disabled []string) []string {
	if len(peers) == 0 || len(disabled) == 0 {
		return nil
	}
	listed := make(map[string]bool, len(peers))
	for _, p := range peers {
		listed[p] = true
	}
	out := make([]string, 0, len(disabled))
	seen := make(map[string]bool, len(disabled))
	for _, p := range disabled {
		if listed[p] && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// enabledPeers is the allowlist with the disabled keys taken out: the set that
// gets routes and warming. A disabled peer stays in the config and on the peers
// page — it is the list the routes are built from that it leaves.
func enabledPeers(peers []string, disabled []string) []string {
	if len(disabled) == 0 {
		return peers
	}
	off := make(map[string]bool, len(disabled))
	for _, p := range disabled {
		off[p] = true
	}
	out := make([]string, 0, len(peers))
	for _, p := range peers {
		if !off[p] {
			out = append(out, p)
		}
	}
	return out
}

// peerAliasAlphabet keeps aliases typeable: lowercase letters and digits.
const peerAliasAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

// randomPeerAlias returns a short "peer-xxxx" label no name in used repeats.
func randomPeerAlias(used map[string]bool) string {
	for {
		b := make([]byte, 4)
		for i := range b {
			b[i] = peerAliasAlphabet[rand.IntN(len(peerAliasAlphabet))]
		}
		a := "peer-" + string(b)
		if !used[a] {
			return a
		}
	}
}

// PeerStatsReporter is implemented by tunnels that account for traffic per
// peer (the tunnel page and the API list what it returns).
type PeerStatsReporter interface {
	PeerStats() []PeerStat
}

// PeerStatsUpdater is implemented by tunnels whose per-peer counters need a
// tick to turn into rates (the stats task calls it, like SetStats).
type PeerStatsUpdater interface {
	UpdatePeerStats()
}

// PeerStat is one peer's traffic through a p2p tunnel, as the tunnel page
// lists it. The counters cover the tunnel's current run — a restart starts
// them over, unlike the tunnel-wide totals.
type PeerStat struct {
	Key             string
	CurrentConns    uint64
	TotalConns      uint64
	InputBytes      uint64
	OutputBytes     uint64
	InputRateBytes  uint64
	OutputRateBytes uint64
}

// PeerStats reports each allowlisted peer's traffic, in allowlist order; a
// peer that never connected reports zeros. Counters are live, the rates are
// the ones UpdatePeerStats derived for its last window (zero until it ticks).
// Nil while the tunnel is not running (there is no route to count on).
func (s *p2pTunnel) PeerStats() []PeerStat {
	return peerStatSnapshot(&s.mu, &s.ln, &s.opts.Peers, &s.peerStats)
}

// UpdatePeerStats snapshots the live per-peer counters, deriving each rate
// from the previous snapshot; the stats task calls it on every tick, the way
// it refreshes the tunnel's own stats.
func (s *p2pTunnel) UpdatePeerStats() {
	updatePeerStatSnapshot(&s.mu, &s.ln, &s.peerStats, &s.peerStatsAt, &s.opts.Peers)
}

// peerStatSnapshot builds the report from a route: the live counters paired
// with the allowlist, plus the rates the last UpdatePeerStats left. It takes the
// lock and the field pointers rather than reading the fields itself — the route
// and the allowlist are both replaced under the write lock, so they have to be
// read here, not at the call site. Both tunnels that serve a p2p route — the
// p2p tunnel and the tun hub — read through here, so they cannot report a hub
// and a tunnel differently.
func peerStatSnapshot(mu *sync.RWMutex, ln *net.Listener, peers *[]string, snapshot *[]PeerStat) []PeerStat {
	mu.RLock()
	route, allow, snap := *ln, append([]string(nil), *peers...), append([]PeerStat(nil), *snapshot...)
	mu.RUnlock()

	pl, _ := route.(*peerListener)
	if pl == nil {
		return nil
	}

	out := peerCounters(pl, allow)
	for i := range out {
		// The snapshot is in allowlist order too, so the rates line up by
		// position.
		if i < len(snap) {
			out[i].InputRateBytes = snap[i].InputRateBytes
			out[i].OutputRateBytes = snap[i].OutputRateBytes
		}
	}
	return out
}

// updatePeerStatSnapshot takes the next per-peer snapshot and stores it, with
// each rate derived from the previous one. The lock and the field pointers are
// its arguments so the p2p tunnel and the tun hub run one implementation over
// their own route — a hub's rates and a p2p tunnel's are the same numbers by
// construction, not by copy.
func updatePeerStatSnapshot(mu *sync.RWMutex, ln *net.Listener, dst *[]PeerStat, dstAt *time.Time, peers *[]string) {
	mu.Lock()
	defer mu.Unlock()

	pl, _ := (*ln).(*peerListener)
	if pl == nil {
		*dst, *dstAt = nil, time.Time{}
		return
	}

	now := time.Now()
	d := now.Sub(*dstAt)
	prev := make(map[string]PeerStat, len(*dst))
	for _, p := range *dst {
		prev[p.Key] = p
	}

	snapshot := peerCounters(pl, *peers)
	if d > 0 {
		for i, p := range snapshot {
			before := prev[p.Key]
			snapshot[i].InputRateBytes = rate(p.InputBytes, before.InputBytes, d)
			snapshot[i].OutputRateBytes = rate(p.OutputBytes, before.OutputBytes, d)
		}
	}
	*dst, *dstAt = snapshot, now
}

// peerCounters pairs every peer in the allowlist snapshot with its live
// counters, in allowlist order.
func peerCounters(pl *peerListener, peers []string) []PeerStat {
	traffic := pl.peerTraffic()
	out := make([]PeerStat, 0, len(peers))
	for _, k := range peers {
		st := PeerStat{Key: k}
		if c := traffic[k]; c != nil {
			st.CurrentConns = c.Get(stats.KindCurrentConns)
			st.TotalConns = c.Get(stats.KindTotalConns)
			st.InputBytes = c.Get(stats.KindInputBytes)
			st.OutputBytes = c.Get(stats.KindOutputBytes)
		}
		out = append(out, st)
	}
	return out
}

// rate returns the per-second rate between two cumulative counters over d. A
// counter that went backwards (a replaced route) reads as no traffic.
func rate(current, previous uint64, d time.Duration) uint64 {
	if current <= previous || d <= 0 {
		return 0
	}
	return uint64(float64(current-previous) / d.Seconds())
}

// SetPeers applies a new inbound allowlist in place: the process-wide host's
// routes are reconciled (all-or-nothing) and the tunnel's options are swapped,
// so the service and its listener keep running and a live peer stream is not
// cut. The allowlist gates NEW streams: a removed peer's established streams
// run until they end on their own, and its counters leave the list. A disabled
// peer is the same thing with its place in the list kept — no route, no
// warming, still on the peers page, so it can be switched back on. ctx carries
// the action id of the save, named in the warm-up's p2p seam log line.
func (s *p2pTunnel) SetPeers(ctx context.Context, peers []string, aliases map[string]string, disabled []string) error {
	if s.IsClosed() {
		return ErrTunnelClosed
	}

	s.mu.RLock()
	pl, _ := s.ln.(*peerListener)
	s.mu.RUnlock()
	if pl == nil {
		return errors.New("p2p tunnel is not running")
	}

	normalized := NormalizePeerAliases(peers, aliases)
	off := NormalizePeerDisabled(peers, disabled)
	enabled := enabledPeers(peers, off)
	if err := p2pHost.reconcile(pl, enabled); err != nil {
		return err
	}

	s.mu.Lock()
	s.opts.Peers = peers
	s.opts.PeerAliases = normalized
	s.opts.PeerDisabled = off
	s.mu.Unlock()

	// A peer added here must get the same head start a peer configured at Run
	// time does, or its row would stay blank until it happens to dial in.
	p2pHost.warmPeers(ctx, enabled)
	return nil
}

// Close stops the service, drops the peer routes and gives the manager
// reference back. It is idempotent; the shared identity file is kept.
func (s *p2pTunnel) Close() error {
	defer func() {
		select {
		case <-s.cclose:
		default:
			close(s.cclose)
		}
	}()

	s.mu.Lock()
	forward, ln := s.forward, s.ln
	s.forward, s.ln = nil, nil
	s.mu.Unlock()

	var err error
	if forward != nil {
		err = forward.Close()
	}
	// ln is set exactly when Run claimed the routes, so a tunnel that never
	// acquired (or rolled back a failed Run) releases nothing here.
	if ln != nil {
		p2pHost.unregister(ln)
		p2pHost.release()
	}
	return err
}

func (s *p2pTunnel) IsClosed() bool {
	select {
	case <-s.cclose:
		return true
	default:
		return false
	}
}

func (s *p2pTunnel) Err() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.err
}

func (s *p2pTunnel) setErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil && s.err == nil {
		s.err = err
	}
}
