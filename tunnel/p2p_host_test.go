package tunnel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-gost/core/observer/stats"
	"github.com/go-gost/p2p"
	cfg "github.com/go-gost/wisper/config"
)

// peerPipe returns the conn shape the manager sees for an inbound stream from
// a given peer plus the dialing peer's far end: a net.Pipe conn whose
// RemoteAddr is the peer key.

// TestMain disables the host teardown grace by default: most tests assert the
// manager is idle immediately after the last Close. TestP2PHostGraceKeepsHost-
// AcrossRestart overrides the variable to exercise the grace path itself.
func TestMain(m *testing.M) {
	p2pHostTeardownGrace = 0
	os.Exit(m.Run())
}

func peerPipe(peer string) (inbound, far net.Conn) {
	far, inbound = net.Pipe()
	return peerConn{Conn: inbound, peer: peer}, far
}

// peerConn is a net.Conn whose RemoteAddr carries the peer key, the way the
// p2p listener presents inbound streams.
type peerConn struct {
	net.Conn
	peer string
}

func (c peerConn) RemoteAddr() net.Addr { return peerRouteAddr(c.peer) }

// TestP2PHostManagerRefcount covers the singleton's lifetime: the first
// acquire starts the host, later ones only take a reference, and the host is
// stopped (routes included) only when the last reference goes.
func TestP2PHostManagerRefcount(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	// Unreachable relay: the connect fails instantly and, by design, non-fatally.
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: "wss://127.0.0.1:1/derp", Direct: &directOff}}})

	m := p2pHost
	if m.refs != 0 || m.host != nil {
		t.Fatal("manager is not idle: a previous test leaked a reference")
	}
	// Keep the singleton idle even if an assertion below aborts the test.
	defer func() {
		for m.refs > 0 {
			m.release()
		}
	}()

	host, err := m.acquire(context.Background())
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	if host == nil {
		t.Fatal("first acquire returned a nil host")
	}
	if m.refs != 1 {
		t.Fatalf("refs after first acquire = %d, want 1", m.refs)
	}

	h2, err := m.acquire(context.Background())
	if err != nil {
		t.Fatalf("second acquire: %v", err)
	}
	if h2 != host {
		t.Fatal("second acquire started a second host")
	}
	if m.refs != 2 {
		t.Fatalf("refs after second acquire = %d, want 2", m.refs)
	}

	m.release()
	if m.host == nil || m.refs != 1 {
		t.Fatalf("after one release: host %v refs %d; want the host still running with 1 ref", m.host, m.refs)
	}

	m.release()
	if m.host != nil || m.ln != nil || m.refs != 0 {
		t.Fatalf("after the last release: host %v ln %v refs %d; want the host stopped", m.host, m.ln, m.refs)
	}
}

// TestP2PHostManagerRoutes covers the route table: batch registration that is
// all-or-nothing, N peers sharing one listener, dispatch by peer key,
// unregistration by the owning listener only, and the queue semantics the
// route exposes to its gost service.
func TestP2PHostManagerRoutes(t *testing.T) {
	m := &p2pHostManager{routes: make(map[string]*peerListener)}

	ln, err := m.register([]string{"k1"})
	if err != nil {
		t.Fatalf("register k1: %v", err)
	}
	if got := ln.Addr().String(); got != "k1" {
		t.Fatalf("route addr = %q, want the peer key", got)
	}
	if _, err := m.register([]string{"k1"}); err == nil {
		t.Fatal("a peer key was registered twice; it belongs to exactly one tunnel")
	}

	// N peers share the route: every key of the list resolves to one listener.
	ln2, err := m.register([]string{"k2", "k3"})
	if err != nil {
		t.Fatalf("register k2+k3: %v", err)
	}
	if m.routes["k2"] != ln2 || m.routes["k3"] != ln2 {
		t.Fatal("the allowlist's peers did not share one route")
	}
	if got := ln2.Addr().String(); got != "k2,k3" {
		t.Fatalf("route addr = %q, want the allowlist", got)
	}

	// All-or-nothing: a duplicate rolls the whole batch back, so a
	// half-registered tunnel cannot linger in the table.
	if _, err := m.register([]string{"k4", "k3"}); err == nil {
		t.Fatal("a batch containing an already-routed peer was accepted")
	} else if !strings.Contains(err.Error(), "k3") {
		t.Fatalf("register error = %v, want it to name the duplicate peer", err)
	}
	if _, ok := m.routes["k4"]; ok {
		t.Fatal("the failed batch left k4 routed")
	}
	ln4, err := m.register([]string{"k4"})
	if err != nil {
		t.Fatalf("register k4 after the rollback: %v", err)
	}

	// The route is a queue keyed by peer: a delivery lands on Accept.
	inbound, far := peerPipe("k2")
	defer far.Close()
	m.dispatch(inbound)
	got, err := ln2.Accept()
	if err != nil {
		t.Fatalf("Accept: %v", err)
	}
	if a := got.RemoteAddr(); a == nil || a.String() != "k2" {
		t.Fatalf("Accept returned a conn from %v, want the k2 stream", a)
	}
	// The accepted conn is the service's, not the route's: unregistering below
	// must not (and cannot) close it.
	_ = got.Close()

	// A listener that owns no route (never registered, or already replaced) is
	// a no-op: unregistering it must not touch another route, nor close it.
	stranger := newPeerListener([]string{"k4"})
	m.unregister(stranger)
	if m.routes["k4"] != ln4 {
		t.Fatal("unregistering an unknown listener removed another listener's route")
	}
	select {
	case <-stranger.closed:
		t.Fatal("unregister closed a route it did not own")
	default:
	}

	// Unregistering the route removes every key it owns and closes it.
	m.unregister(ln2)
	if _, ok := m.routes["k2"]; ok {
		t.Fatal("unregister left k2 routed")
	}
	if _, ok := m.routes["k3"]; ok {
		t.Fatal("unregister left k3 routed")
	}
	if _, err := ln2.Accept(); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Accept on the unregistered route = %v, want net.ErrClosed", err)
	}

	// Re-registering a freed key works, and Close drops its queued conns.
	ln5, err := m.register([]string{"k2"})
	if err != nil {
		t.Fatalf("register k2 after unregister: %v", err)
	}
	local, remote := net.Pipe()
	defer local.Close()
	ln5.(*peerListener).deliver(remote)
	if err := ln5.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := ln5.Accept(); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Accept after Close = %v, want net.ErrClosed", err)
	}
	if _, err := local.Read(make([]byte, 1)); err == nil {
		t.Fatal("Close left the queued conn open")
	}
}

// TestP2PHostManagerReconcile: an allowlist change in place. The listener is
// the same object (the service keeps running), keys are added and dropped for
// it alone, a dropped peer's counters go with it, and a change that would steal
// another tunnel's key is refused whole.
func TestP2PHostManagerReconcile(t *testing.T) {
	m := &p2pHostManager{routes: make(map[string]*peerListener)}

	ln, err := m.register([]string{"k1", "k2"})
	if err != nil {
		t.Fatalf("register k1+k2: %v", err)
	}
	pl := ln.(*peerListener)
	other, err := m.register([]string{"k3"})
	if err != nil {
		t.Fatalf("register k3: %v", err)
	}

	// A delivered stream gives k2 counters to lose.
	inbound, far := peerPipe("k2")
	defer far.Close()
	m.dispatch(inbound)
	if _, err := ln.Accept(); err != nil {
		t.Fatalf("Accept: %v", err)
	}
	if len(pl.peerTraffic()) != 1 {
		t.Fatalf("peer traffic = %v, want one entry for k2", pl.peerTraffic())
	}

	// Swap the list: k4 in, k2 out, k1 kept.
	if err := m.reconcile(pl, []string{"k1", "k4"}); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if m.routes["k1"] != ln || m.routes["k4"] != ln {
		t.Fatal("reconcile did not claim the new key for the same route")
	}
	if _, ok := m.routes["k2"]; ok {
		t.Fatal("reconcile left a dropped key routed")
	}
	if m.routes["k3"] != other {
		t.Fatal("reconcile touched another tunnel's route")
	}
	if got := ln.Addr().String(); got != "k1,k4" {
		t.Fatalf("route addr = %q, want the new allowlist", got)
	}
	if len(pl.peerTraffic()) != 0 {
		t.Fatalf("peer traffic = %v, want the dropped peer's counters gone", pl.peerTraffic())
	}

	// All-or-nothing: k3 belongs to another tunnel, so nothing changes.
	if err := m.reconcile(pl, []string{"k3"}); err == nil {
		t.Fatal("a conflicting key was accepted")
	} else if !strings.Contains(err.Error(), "k3") {
		t.Fatalf("reconcile error = %v, want it to name the conflicting peer", err)
	}
	if m.routes["k1"] != ln || m.routes["k4"] != ln || m.routes["k3"] != other {
		t.Fatal("a refused reconcile changed the route table")
	}
	if got := ln.Addr().String(); got != "k1,k4" {
		t.Fatalf("route addr after the refusal = %q, want the accepted list", got)
	}
}

// TestP2PHostManagerDispatchUnknownPeer: an inbound stream from a peer with no
// route is closed, not delivered anywhere — the allowlist has no fallback.
func TestP2PHostManagerDispatchUnknownPeer(t *testing.T) {
	m := &p2pHostManager{routes: make(map[string]*peerListener)}

	// net.Pipe's RemoteAddr is the literal "pipe", which no manager registers.
	peer, inbound := net.Pipe()
	defer peer.Close()
	_ = peer.SetReadDeadline(time.Now().Add(5 * time.Second))

	m.dispatch(inbound)

	if _, err := peer.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("read from the peer end = %v, want EOF (the unknown peer's conn must be closed)", err)
	}
}

// TestEnsureP2PIdentity: the identity materializes on demand — no tunnel or
// entrypoint has to run — so two sides can exchange keys before configuring
// anything. It never starts the shared host.
func TestEnsureP2PIdentity(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: "wss://127.0.0.1:1/derp", Direct: &directOff}}})
	if p2pHost.refs != 0 || p2pHost.host != nil {
		t.Fatal("manager is not idle: a previous test leaked a reference")
	}

	pub, err := EnsureP2PIdentity()
	if err != nil {
		t.Fatalf("EnsureP2PIdentity: %v", err)
	}
	if len(pub) != 43 {
		t.Fatalf("public key = %q (%d chars), want a 43-char base64 key", pub, len(pub))
	}
	// The key is read with no relay connection: no host, no reference.
	if p2pHost.host != nil || p2pHost.refs != 0 {
		t.Fatalf("EnsureP2PIdentity started the host: host %v refs %d", p2pHost.host, p2pHost.refs)
	}

	keyPath := P2PHostKeyPath()
	fi, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("host.key: %v", err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("host.key mode = %o, want 600", perm)
	}

	// Stable across calls, and the same key once a host runs on the same file.
	again, err := EnsureP2PIdentity()
	if err != nil {
		t.Fatalf("second EnsureP2PIdentity: %v", err)
	}
	if again != pub {
		t.Fatalf("identity changed between calls: %q != %q", again, pub)
	}

	tn := NewP2PTunnel(IDOption("identity"), EndpointOption("127.0.0.1:9"), PeersOption(testPeerKey))
	if err := tn.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := p2pHost.PublicKey(); got != pub {
		t.Fatalf("running host key = %q, want the materialized %q", got, pub)
	}
	if got, err := EnsureP2PIdentity(); err != nil || got != pub {
		t.Fatalf("EnsureP2PIdentity while the host runs = %q, %v; want the same key", got, err)
	}
	if err := tn.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// The host is idle again; P2PHostPublicKey still reports the identity.
	if got := P2PHostPublicKey(); got != pub {
		t.Fatalf("P2PHostPublicKey with the host idle = %q, want %q", got, pub)
	}
}

// TestEnsureP2PIdentityConcurrent: the identity is created once even when
// several callers ask for it at the same time. Every caller must see the same
// key and the file must stay 0600.
func TestEnsureP2PIdentityConcurrent(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: "wss://127.0.0.1:1/derp", Direct: &directOff}}})
	if p2pHost.refs != 0 || p2pHost.host != nil {
		t.Fatal("manager is not idle: a previous test leaked a reference")
	}

	const n = 16
	pubs := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			pubs[i], errs[i] = EnsureP2PIdentity()
		}(i)
	}
	wg.Wait()

	for i := range pubs {
		if errs[i] != nil {
			t.Fatalf("caller %d: %v", i, errs[i])
		}
		if pubs[i] != pubs[0] {
			t.Fatalf("caller %d got %q, want %q", i, pubs[i], pubs[0])
		}
	}
	if len(pubs[0]) != 43 {
		t.Fatalf("public key = %q (%d chars), want a 43-char base64 key", pubs[0], len(pubs[0]))
	}
	fi, err := os.Stat(P2PHostKeyPath())
	if err != nil {
		t.Fatalf("host.key: %v", err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("host.key mode = %o, want 600", perm)
	}
}

// TestResetP2PIdentity: a reset rotates the identity without starting the
// host — the key is materialized on read, so the settings page can show the
// new value even when no p2p consumer runs. Each reset is a new key.
func TestResetP2PIdentity(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: "wss://127.0.0.1:1/derp", Direct: &directOff}}})
	if p2pHost.refs != 0 || p2pHost.host != nil {
		t.Fatal("manager is not idle: a previous test leaked a reference")
	}

	old, err := EnsureP2PIdentity()
	if err != nil {
		t.Fatalf("EnsureP2PIdentity: %v", err)
	}
	got, err := ResetP2PIdentity()
	if err != nil {
		t.Fatalf("ResetP2PIdentity: %v", err)
	}
	if got == old {
		t.Fatal("reset returned the old public key")
	}
	if len(got) != 43 {
		t.Fatalf("public key = %q (%d chars), want a 43-char base64 key", got, len(got))
	}
	again, err := EnsureP2PIdentity()
	if err != nil || again != got {
		t.Fatalf("identity after reset = %q, %v; want %q", again, err, got)
	}
	fi, err := os.Stat(P2PHostKeyPath())
	if err != nil {
		t.Fatalf("host.key: %v", err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("host.key mode = %o, want 600", perm)
	}
	if p2pHost.host != nil || p2pHost.refs != 0 {
		t.Fatalf("reset started the host: host %v refs %d", p2pHost.host, p2pHost.refs)
	}

	// Every reset is a new identity.
	third, err := ResetP2PIdentity()
	if err != nil || third == got {
		t.Fatalf("second reset = %q, %v; want a key different from %q", third, err, got)
	}
}

// TestResetP2PIdentityStopsRunningHost: the running host captures its key when
// it is built, so the reset must tear it down; otherwise the old identity would
// keep serving until the process restarted.
func TestResetP2PIdentityStopsRunningHost(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: "wss://127.0.0.1:1/derp", Direct: &directOff}}})
	tn := NewP2PTunnel(IDOption("reset-host"), EndpointOption("127.0.0.1:9"), PeersOption(testPeerKey))
	if err := tn.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	t.Cleanup(func() { _ = tn.Close() })
	old := p2pHost.PublicKey()
	if old == "" || !P2PHostRunning() {
		t.Fatal("host is not running after Run")
	}

	pub, err := ResetP2PIdentity()
	if err != nil {
		t.Fatalf("ResetP2PIdentity: %v", err)
	}
	if P2PHostRunning() {
		t.Fatal("host still running after reset")
	}
	if pub == old {
		t.Fatal("reset kept the host key")
	}
}

// TestResetP2PIdentityKeepsHostOnWriteFailure: the write must commit before
// the host is torn down. A reset that cannot replace the file reports the error
// and keeps the old identity serving — the alternative would destroy a working
// identity for nothing.
func TestResetP2PIdentityKeepsHostOnWriteFailure(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: "wss://127.0.0.1:1/derp", Direct: &directOff}}})
	tn := NewP2PTunnel(IDOption("reset-write-fail"), EndpointOption("127.0.0.1:9"), PeersOption(testPeerKey))
	if err := tn.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	t.Cleanup(func() { _ = tn.Close() })

	old := p2pHost.PublicKey()
	oldHex, _, err := readIdentity(P2PHostKeyPath())
	if err != nil {
		t.Fatalf("read old identity: %v", err)
	}

	identityRename = func(string, string) error { return errors.New("injected rename failure") }
	t.Cleanup(func() { identityRename = os.Rename })

	pub, err := ResetP2PIdentity()
	if err == nil || pub != "" {
		t.Fatalf("reset = %q, %v; want an error and no new key", pub, err)
	}
	if !P2PHostRunning() {
		t.Fatal("a failed reset stopped the running host")
	}
	if got := p2pHost.PublicKey(); got != old {
		t.Fatalf("running host key = %q, want the old key %q", got, old)
	}
	hexKey, publicKey, err := readIdentity(P2PHostKeyPath())
	if err != nil || hexKey != oldHex || publicKey != old {
		t.Fatalf("identity file after a failed reset = %q/%q, %v; want the old key", hexKey, publicKey, err)
	}
	entries, err := os.ReadDir(filepath.Dir(P2PHostKeyPath()))
	if err != nil {
		t.Fatalf("read identity dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "host.key" {
		t.Fatalf("identity dir = %v, want only host.key (no temp file left)", entries)
	}
}

// peerDatagramPipe is peerPipe's datagram twin: the inbound conn also
// satisfies net.PacketConn, the shape p2p's Listen hands over for a udp
// tunnel.
func peerDatagramPipe(peer string) (inbound, far net.Conn) {
	far, in := net.Pipe()
	return peerDatagramStream{peerConn: peerConn{Conn: in, peer: peer}}, far
}

type peerDatagramStream struct {
	peerConn
}

func (c peerDatagramStream) ReadFrom(b []byte) (int, net.Addr, error) {
	n, err := c.Read(b)
	return n, c.RemoteAddr(), err
}

func (c peerDatagramStream) WriteTo(b []byte, _ net.Addr) (int, error) { return c.Write(b) }

// TestPeerListenerDeliversDatagramConn: a udp tunnel's stream reaches the
// service as a datagram conn — the shape the local handler tells udp by, which
// x's WrapConn would strip — while its bytes still land in the peer's counters.
func TestPeerListenerDeliversDatagramConn(t *testing.T) {
	ln := newPeerListener([]string{"peer-a"})
	inbound, far := peerDatagramPipe("peer-a")
	defer far.Close()
	ln.deliver(inbound)

	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			accepted <- c
		}
	}()

	var c net.Conn
	select {
	case c = <-accepted:
	case <-time.After(3 * time.Second):
		t.Fatal("datagram stream was not accepted")
	}

	if _, ok := c.(net.PacketConn); !ok {
		t.Fatal("a udp tunnel stream must be delivered as a net.PacketConn")
	}
	if got := c.RemoteAddr().String(); got != "peer-a" {
		t.Fatalf("remote addr = %q, want the peer key", got)
	}

	// The conn counts into the peer's counters (the per-peer table's source).
	pStats := ln.peerStat("peer-a")
	if got := pStats.Get(stats.KindCurrentConns); got != 1 {
		t.Fatalf("current conns = %d, want 1 while the stream is open", got)
	}

	go func() { _, _ = far.Write([]byte("in")) }()
	buf := make([]byte, 8)
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, err := c.Read(buf)
	if err != nil || string(buf[:n]) != "in" {
		t.Fatalf("read %q, %v; want in", buf[:n], err)
	}
	if got := pStats.Get(stats.KindInputBytes); got != 2 {
		t.Fatalf("input bytes = %d, want 2", got)
	}

	go func() { _, _ = c.Write([]byte("out")) }()
	out := make([]byte, 8)
	_ = far.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, err = far.Read(out)
	if err != nil || string(out[:n]) != "out" {
		t.Fatalf("far read %q, %v; want out", out[:n], err)
	}
	// The counter is added after the write unblocks the reader, so poll.
	deadline := time.Now().Add(2 * time.Second)
	for pStats.Get(stats.KindOutputBytes) != 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := pStats.Get(stats.KindOutputBytes); got != 3 {
		t.Fatalf("output bytes = %d, want 3", got)
	}

	if err := c.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if got := pStats.Get(stats.KindCurrentConns); got != 0 {
		t.Fatalf("current conns after close = %d, want 0", got)
	}
}

// TestP2PHostKeyPathWithoutHome: Android defines neither $XDG_CONFIG_HOME nor
// $HOME, which is what os.UserConfigDir() needs — the identity path must still
// resolve, from wisper's own config directory (the app hands its files dir to
// config.Init). This is what made creating a tun entrypoint fail on the phone.
func TestP2PHostKeyPathWithoutHome(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")

	got := P2PHostKeyPath()
	if !filepath.IsAbs(got) {
		t.Fatalf("P2PHostKeyPath() = %q, want an absolute path with no $HOME/$XDG_CONFIG_HOME", got)
	}
	if want := filepath.Join("p2p", "host.key"); !strings.HasSuffix(got, want) {
		t.Fatalf("P2PHostKeyPath() = %q, want it to end in %q", got, want)
	}
}

// knock drives one refused inbound stream through the real path: a pipe conn
// whose RemoteAddr is the peer key, the way the p2p listener presents it.
func knock(m *p2pHostManager, key string) {
	inbound, far := peerPipe(key)
	defer far.Close()
	m.dispatch(inbound)
}

// TestPendingPeersRecordAndDismiss: one entry per key, counted across knocks,
// forgotten on request, and its absence is not an error.
func TestPendingPeersRecordAndDismiss(t *testing.T) {
	m := &p2pHostManager{routes: make(map[string]*peerListener)}
	const key = "kQ7Zm0Q0Y2r0k9v2mQm1Z2yq8S5w1Kc3x7bN0rH4tUg"

	knock(m, key)
	knock(m, key)

	got := m.pendingSnapshot()
	if len(got) != 1 {
		t.Fatalf("pending = %d entries, want 1: one entry per key", len(got))
	}
	if got[0].Key != key || got[0].Attempts != 2 {
		t.Fatalf("pending = %+v, want key %s with 2 attempts", got[0], key)
	}
	if got[0].FirstSeen.IsZero() || got[0].LastSeen.Before(got[0].FirstSeen) {
		t.Fatalf("timestamps = %v/%v, want the first at or before the last", got[0].FirstSeen, got[0].LastSeen)
	}

	if !m.dismissPending(key) {
		t.Error("dismissPending = false for a key that knocked")
	}
	if m.dismissPending(key) {
		t.Error("dismissPending = true for a key that is not recorded")
	}
	if n := len(m.pendingSnapshot()); n != 0 {
		t.Fatalf("pending = %d entries after dismiss, want 0", n)
	}

	// Newest first: the page shows the most recent ask at the top.
	for i, key := range []string{"key-old", "key-mid", "key-new"} {
		m.notePending(key)
		m.pending[key].LastSeen = time.Now().Add(time.Duration(i) * time.Second)
	}
	ordered := m.pendingSnapshot()
	if len(ordered) != 3 || ordered[0].Key != "key-new" || ordered[2].Key != "key-old" {
		t.Fatalf("pending order = %+v, want key-new, key-mid, key-old", ordered)
	}
}

// TestPendingPeersExpireAndEvict: the list is a notice, not a log — an entry
// past the TTL is gone, and the list cannot be grown past its bound by anyone
// who can reach the relay.
func TestPendingPeersExpireAndEvict(t *testing.T) {
	m := &p2pHostManager{routes: make(map[string]*peerListener)}
	now := time.Now()

	m.notePending("stale")
	m.pending["stale"] = &pendingPeer{
		Key:       "stale",
		FirstSeen: now.Add(-2 * p2pPendingTTL),
		LastSeen:  now.Add(-2 * p2pPendingTTL),
		Attempts:  1,
	}
	if n := len(m.pendingSnapshot()); n != 0 {
		t.Fatalf("pending = %d entries, want 0: a knock older than the TTL is retired", n)
	}

	for i := 0; i < p2pPendingMax; i++ {
		key := fmt.Sprintf("key-%02d", i)
		m.notePending(key)
		m.pending[key].LastSeen = now.Add(time.Duration(i) * time.Second)
	}
	m.notePending("newest")

	if n := len(m.pending); n != p2pPendingMax {
		t.Fatalf("pending holds %d entries, want the cap %d", n, p2pPendingMax)
	}
	if _, ok := m.pending["key-00"]; ok {
		t.Error("the least recently seen knock was not evicted")
	}
	if _, ok := m.pending["newest"]; !ok {
		t.Error("the new knock was not recorded")
	}
}

// TestPendingPeersClearedWithHost: with no host running nobody can knock, so
// the records go with it rather than outliving their reason to exist.
func TestPendingPeersClearedWithHost(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: "wss://127.0.0.1:1/derp", Direct: &directOff}}})

	if _, err := AcquireP2PHost(context.Background()); err != nil {
		t.Fatalf("AcquireP2PHost: %v", err)
	}
	p2pHost.notePending("kQ7Zm0Q0Y2r0k9v2mQm1Z2yq8S5w1Kc3x7bN0rH4tUg")
	if n := len(p2pHost.pendingSnapshot()); n != 1 {
		t.Fatalf("pending = %d entries before release, want 1", n)
	}

	ReleaseP2PHost()

	if n := len(p2pHost.pendingSnapshot()); n != 0 {
		t.Fatalf("pending = %d entries after the host stopped, want 0", n)
	}
}

// TestP2PPendingPeersFiltersListedKeys: a key any tunnel lists is not a
// requesting peer — it already has a row of its own on the peers page. A
// switched-off key is listed too (the disabled set is a subset of the listed
// one), so the same pass covers it.
func TestP2PPendingPeersFiltersListedKeys(t *testing.T) {
	t.Chdir(t.TempDir()) // Delete/SaveConfig reach for ./wisper.yaml without a config dir
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: "wss://127.0.0.1:1/derp"}}})

	const (
		listed  = "key-listed"
		off     = "key-disabled"
		unknown = "key-unknown"
	)

	tun := NewP2PTunnel(
		IDOption("pending-filter"),
		PeersOption(listed, off),
		PeerDisabledOption([]string{off}),
	)
	Add(tun)
	defer Delete("pending-filter")

	p2pHost.notePending(listed)
	p2pHost.notePending(off)
	p2pHost.notePending(unknown)
	defer func() {
		p2pHost.dismissPending(listed)
		p2pHost.dismissPending(off)
		p2pHost.dismissPending(unknown)
	}()

	got := P2PPendingPeers()
	if len(got) != 1 || got[0].Key != unknown {
		t.Fatalf("pending = %+v, want only %s", got, unknown)
	}
}

// TestP2PHostRebuildsOnSettingsChange covers the shared host's settings
// lifetime: the host captures its build settings once, so a changed direct
// path (or relay/STUN) must replace it — otherwise the settings toggle is dead
// while any consumer holds a reference. Unchanged settings keep the host, so a
// save that does not touch p2p does not churn it.
func TestP2PHostRebuildsOnSettingsChange(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const derp = "wss://127.0.0.1:1/derp"
	on := true
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: derp, Direct: &on}}})

	m := p2pHost
	if m.refs != 0 || m.host != nil {
		t.Fatal("manager is not idle: a previous test leaked a reference")
	}
	defer func() {
		for m.refs > 0 {
			m.release()
		}
	}()

	host1, err := m.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}

	off := false
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: derp, Direct: &off}}})

	host2, err := m.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire after a settings change: %v", err)
	}
	if host2 == host1 {
		t.Fatal("acquire reused the host after the p2p settings changed")
	}

	host3, err := m.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if host3 != host2 {
		t.Fatal("acquire rebuilt the host with unchanged settings")
	}
}

// TestAcquireThreadsFaultsToEngine pins the full settings→engine wiring: a
// faults block on settings.p2p must reach the shared host's engine, where the
// engine itself announces the active knobs at startup. The assertion is the
// engine's own warning line, not a copy of the struct — a config that reached
// only p2p.Config.Faults and never newFaults would log nothing.
func TestAcquireThreadsFaultsToEngine(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{
		Derp:   "wss://127.0.0.1:1/derp",
		Direct: &directOff,
		Faults: &p2p.FaultsConfig{DropDataRate: 0.5},
	}}})

	m := p2pHost
	if m.refs != 0 || m.host != nil {
		t.Fatal("manager is not idle: a previous test leaked a reference")
	}
	defer func() {
		for m.refs > 0 {
			m.release()
		}
	}()

	if _, err := m.acquire(context.Background()); err != nil {
		t.Fatalf("acquire: %v", err)
	}

	got := buf.String()
	if !strings.Contains(got, "fault injection is on") {
		t.Fatalf("the engine did not announce the threaded faults: %q", got)
	}
	if !strings.Contains(got, "dropDataRate(0.5)") {
		t.Fatalf("the engine did not name the threaded knob: %q", got)
	}
}

// TestP2PHostManagerDispatchDemuxesControlStream: a hub route demuxes its
// inbound byte streams by their first bytes. The control magic goes to the
// hub that owns the route's spokes; a datagram stream is a tun link and is not
// read at all; anything else is a tun stream and keeps every byte it arrived
// with, replayed after the peek.
func TestP2PHostManagerDispatchDemuxesControlStream(t *testing.T) {
	m := &p2pHostManager{routes: make(map[string]*peerListener)}
	ln := newPeerListener([]string{"peerB", "peerC"})
	m.routes["peerB"] = ln
	m.routes["peerC"] = ln
	defer func() {
		ln.Close()
		m.unregister(ln)
	}()

	h := newFakeP2PHandler()
	ch := newControlHub("hub1", map[string][]netip.Prefix{
		"peerB": {netip.MustParsePrefix("192.168.0.0/16")},
	}, h, testLogger())
	ln.setControl(ch)
	if err := ch.Register("peerB"); err != nil {
		t.Fatalf("Register: %v", err)
	}
	defer ch.Unregister("peerB")

	// A datagram stream first: the tun link, which must be delivered without
	// the hub reading a single byte off it.
	datagram, datagramFar := peerDatagramPipe("peerC")
	defer datagramFar.Close()
	m.dispatch(datagram)

	accepted := make(chan net.Conn, 4)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			accepted <- c
		}
	}()

	got := acceptWithin(t, accepted, "the tun link's datagram stream")
	if _, ok := got.(net.PacketConn); !ok {
		t.Fatal("a datagram stream must keep its net.PacketConn shape")
	}
	go func() { _, _ = datagramFar.Write([]byte("ip")) }()
	buf := make([]byte, 8)
	_ = got.SetReadDeadline(time.Now().Add(3 * time.Second))
	if n, err := got.Read(buf); err != nil || string(buf[:n]) != "ip" {
		t.Fatalf("read %q, %v; want ip, untouched by the peek", buf[:n], err)
	}

	// The control stream: the magic first, then a claim. It must reach the
	// hub and not the service.
	ctrl, ctrlFar := peerPipe("peerB")
	defer ctrlFar.Close()
	go func() {
		_, _ = ctrlFar.Write(append(append([]byte(nil), ControlMagic...),
			framed(t, claimMessage{Type: ctrlTypeClaim, V: 1, Add: []string{"192.168.50.0/24"}})...))
	}()
	m.dispatch(ctrl)

	want := netip.MustParsePrefix("192.168.50.0/24")
	waitFor(t, "the control stream must reach the hub", func() bool {
		_, ok := h.installed()[want]
		return ok
	})

	// A tun stream that announces nothing but its own first packet: the peek
	// finds no magic, so the stream is delivered to the service whole.
	tun, tunFar := peerPipe("peerC")
	defer tunFar.Close()
	go func() { _, _ = tunFar.Write([]byte("GOST-tun-link")) }()
	m.dispatch(tun)

	stream := acceptWithin(t, accepted, "the tun stream without the magic")
	_ = stream.SetReadDeadline(time.Now().Add(3 * time.Second))
	// Read to completion, as a handler does: the replayed prefix and the rest
	// of the stream may arrive as separate reads.
	replayed := make([]byte, len("GOST-tun-link"))
	if _, err := io.ReadFull(stream, replayed); err != nil {
		t.Fatalf("read the tun stream: %v", err)
	}
	if string(replayed) != "GOST-tun-link" {
		t.Fatalf("read %q, want the spoke's bytes replayed", replayed)
	}
}

// acceptWithin takes one conn off the service's accept queue, failing the test
// with what none arrived for.
func acceptWithin(t *testing.T, conns <-chan net.Conn, what string) net.Conn {
	t.Helper()
	select {
	case c := <-conns:
		return c
	case <-time.After(3 * time.Second):
		t.Fatalf("%s: nothing was accepted", what)
		return nil
	}
}

// TestP2PHostConfigIPv6: the host config is what p2p actually reads, so the
// saved switch must reach p2p.Config and not just the settings struct.
func TestP2PHostConfigIPv6(t *testing.T) {
	for _, on := range []bool{false, true} {
		on := on
		s := &cfg.Settings{P2P: &cfg.P2PSettings{
			Derp: "wss://relay.example/derp",
			Stun: "192.0.2.1:9", // explicit: p2pHostConfig probes a derived STUN
			IPv6: &on,
		}}
		conf, err := p2pHostConfig(s, "test-key")
		if err != nil {
			t.Fatalf("IPv6=%v: p2pHostConfig: %v", on, err)
		}
		if conf.IPv6 != on {
			t.Errorf("IPv6=%v: p2p.Config.IPv6 = %v", on, conf.IPv6)
		}
	}
}

// TestP2PHostSigIncludesIPv6: toggling the IPv6 family must rebuild the host;
// the host captures its config, so a stale signature would keep the old value.
func TestP2PHostSigIncludesIPv6(t *testing.T) {
	on := true
	off := &cfg.Settings{P2P: &cfg.P2PSettings{Derp: "wss://relay.example/derp"}}
	withIPv6 := &cfg.Settings{P2P: &cfg.P2PSettings{
		Derp: "wss://relay.example/derp",
		IPv6: &on,
	}}
	if p2pHostSig(off) == p2pHostSig(withIPv6) {
		t.Fatal("ipv6 change did not change the host signature")
	}
}

func TestP2PHostSigIncludesTransportAndAdvanced(t *testing.T) {
	base := &cfg.Settings{P2P: &cfg.P2PSettings{Derp: "wss://relay.example/derp"}}
	same := &cfg.Settings{P2P: &cfg.P2PSettings{Derp: "wss://relay.example/derp"}}
	if p2pHostSig(base) != p2pHostSig(same) {
		t.Fatal("equal settings produced different host signatures")
	}
	quic := &cfg.Settings{P2P: &cfg.P2PSettings{
		Derp:      "wss://relay.example/derp",
		Transport: "quic",
		QUIC:      &cfg.QUICSettings{MTU: 1400},
	}}
	smux := &cfg.Settings{P2P: &cfg.P2PSettings{
		Derp:     "wss://relay.example/derp",
		Timeouts: &cfg.P2PTimeoutsSettings{Smux: &cfg.SmuxSettings{Interval: "4s"}},
	}}
	if p2pHostSig(base) == p2pHostSig(quic) {
		t.Fatal("transport/quic change did not change the host signature")
	}
	if p2pHostSig(base) == p2pHostSig(smux) {
		t.Fatal("smux change did not change the host signature")
	}
}

// TestP2PHostConfigPunch pins the settings-to-engine boundary: the saved punch
// block must reach p2p.Config with durations parsed, and a bad block must fail
// the build instead of reaching the host.
func TestP2PHostConfigPunch(t *testing.T) {
	tests := []struct {
		name          string
		punch         *cfg.PunchSettings
		want          *p2p.PunchConfig
		wantErr       bool
		wantErrPrefix string
	}{
		{
			name:  "absent block keeps the existing direct path",
			punch: nil,
		},
		{
			name:  "off ignores the other fields",
			punch: &cfg.PunchSettings{Mode: "off", SprayEvery: "2s", Sockets: 150},
		},
		{
			name: "spray",
			punch: &cfg.PunchSettings{
				Mode:        "spray",
				AfterRounds: 2,
				SprayPorts:  256,
				SprayEvery:  "2s",
			},
			want: &p2p.PunchConfig{
				Mode:        "spray",
				AfterRounds: 2,
				SprayPorts:  256,
				SprayEvery:  2 * time.Second,
			},
		},
		{
			name: "sockets",
			punch: &cfg.PunchSettings{
				Mode:         "sockets",
				Sockets:      150,
				SocketWindow: "20s",
				SeedGrace:    "500ms",
			},
			want: &p2p.PunchConfig{
				Mode:         "sockets",
				Sockets:      150,
				SocketWindow: 20 * time.Second,
				SeedGrace:    500 * time.Millisecond,
			},
		},
		{
			name:          "unknown mode",
			punch:         &cfg.PunchSettings{Mode: "sprayx"},
			wantErr:       true,
			wantErrPrefix: "p2p punch config: ",
		},
		{
			name:          "unparsable duration",
			punch:         &cfg.PunchSettings{Mode: "spray", SprayEvery: "soon"},
			wantErr:       true,
			wantErrPrefix: "p2p punch config: ",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &cfg.Settings{P2P: &cfg.P2PSettings{
				Derp:  "wss://relay.example/derp",
				Stun:  "192.0.2.1:9",
				Punch: tc.punch,
			}}
			conf, err := p2pHostConfig(s, "test-key")
			if tc.wantErr {
				if err == nil {
					t.Fatal("p2pHostConfig accepted an invalid punch block")
				}
				if tc.wantErrPrefix != "" && !strings.HasPrefix(err.Error(), tc.wantErrPrefix) {
					t.Fatalf("p2pHostConfig error = %q, want prefix %q", err, tc.wantErrPrefix)
				}
				return
			}
			if err != nil {
				t.Fatalf("p2pHostConfig: %v", err)
			}
			if !reflect.DeepEqual(conf.Punch, tc.want) {
				t.Fatalf("p2p.Config.Punch = %+v, want %+v", conf.Punch, tc.want)
			}
		})
	}
}

// TestP2PHostSigIncludesPunch catches a stale signature: the host captures its
// punch config, so every field (and the presence of the block itself) must take
// part in the rebuild decision, while an unchanged save must not churn it.
func TestP2PHostSigIncludesPunch(t *testing.T) {
	withPunch := func(p *cfg.PunchSettings) *cfg.Settings {
		return &cfg.Settings{P2P: &cfg.P2PSettings{
			Derp:  "wss://relay.example/derp",
			Punch: p,
		}}
	}
	base := withPunch(&cfg.PunchSettings{Mode: "spray", SprayEvery: "2s"})
	baseSig := p2pHostSig(base)
	if same := p2pHostSig(withPunch(&cfg.PunchSettings{Mode: "spray", SprayEvery: "2s"})); same != baseSig {
		t.Error("equal punch settings produced different host signatures")
	}
	if nilSig := p2pHostSig(withPunch(nil)); nilSig == p2pHostSig(withPunch(&cfg.PunchSettings{})) {
		t.Error("an absent punch block and an empty one produced the same host signature")
	}

	tests := []struct {
		name  string
		punch *cfg.PunchSettings
		base  *cfg.PunchSettings
	}{
		{"mode", &cfg.PunchSettings{Mode: "off"}, &cfg.PunchSettings{Mode: "spray"}},
		{"afterRounds", &cfg.PunchSettings{AfterRounds: 3}, &cfg.PunchSettings{}},
		{"sprayPorts", &cfg.PunchSettings{SprayPorts: 512}, &cfg.PunchSettings{}},
		{"sprayEvery", &cfg.PunchSettings{SprayEvery: "3s"}, &cfg.PunchSettings{SprayEvery: "2s"}},
		{"sockets", &cfg.PunchSettings{Sockets: 256}, &cfg.PunchSettings{}},
		{"socketWindow", &cfg.PunchSettings{SocketWindow: "20s"}, &cfg.PunchSettings{}},
		{"seedGrace", &cfg.PunchSettings{SeedGrace: "500ms"}, &cfg.PunchSettings{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if p2pHostSig(withPunch(tc.base)) == p2pHostSig(withPunch(tc.punch)) {
				t.Fatalf("a punch %s change did not change the host signature", tc.name)
			}
		})
	}
}

// TestP2PHostInvalidPunchKeepsLiveHost pins the failure boundary: rebuilding
// the config must fail before a live host is torn down, so a bad punch block
// cannot leave the consumers without a host.
func TestP2PHostInvalidPunchKeepsLiveHost(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const derp = "wss://127.0.0.1:1/derp"
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: derp, Direct: &directOff}}})

	m := p2pHost
	if m.refs != 0 || m.host != nil {
		t.Fatal("manager is not idle: a previous test leaked a reference")
	}
	defer func() {
		for m.refs > 0 {
			m.release()
		}
	}()

	host, err := m.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{
		Derp:   derp,
		Direct: &directOff,
		Punch:  &cfg.PunchSettings{Mode: "sprayx"},
	}}})
	if _, err := m.acquire(context.Background()); err == nil {
		t.Fatal("acquire accepted an invalid punch block")
	}
	if m.host != host {
		t.Fatal("an invalid punch block replaced the live host")
	}
}

// TestP2PHostAcquireFailureKeepsTeardownArmed catches a failed acquire that
// cancels the zero-ref grace timer: the host would stay live and unowned, with
// its relay registration held forever. A successful release arms the timer,
// then a config error must leave it armed so the host still goes away.
func TestP2PHostAcquireFailureKeepsTeardownArmed(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const derp = "wss://127.0.0.1:1/derp"
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: derp, Direct: &directOff}}})

	m := p2pHost
	if m.refs != 0 || m.host != nil {
		t.Fatal("manager is not idle: a previous test leaked a reference")
	}
	t.Cleanup(func() {
		m.mu.Lock()
		m.cancelTeardownLocked()
		m.teardownLocked()
		m.mu.Unlock()
	})
	oldGrace := p2pHostTeardownGrace
	p2pHostTeardownGrace = 50 * time.Millisecond
	t.Cleanup(func() { p2pHostTeardownGrace = oldGrace })

	if _, err := m.acquire(context.Background()); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	m.release()
	m.mu.Lock()
	armed := m.teardown != nil
	m.mu.Unlock()
	if !armed {
		t.Fatal("release did not arm the grace teardown")
	}

	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{
		Derp:   derp,
		Direct: &directOff,
		Punch:  &cfg.PunchSettings{Mode: "sprayx"},
	}}})
	if _, err := m.acquire(context.Background()); err == nil {
		t.Fatal("acquire accepted an invalid punch block")
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		m.mu.Lock()
		gone := m.host == nil
		m.mu.Unlock()
		if gone {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("failed acquire cancelled the pending teardown; the host is still live with zero refs")
		}
		time.Sleep(10 * time.Millisecond)
	}
	m.mu.Lock()
	refs, pending := m.refs, m.teardown != nil
	m.mu.Unlock()
	if refs != 0 {
		t.Fatalf("refs = %d, want 0", refs)
	}
	if pending {
		t.Fatal("teardown timer is still armed after it ran")
	}
}

func TestMeshRouteClaimsOnlyFreeKeys(t *testing.T) {
	const keyA, keyB, keyC = "mesh-key-a", "mesh-key-b", "mesh-key-c"
	explicit, err := p2pHost.register([]string{keyC})
	if err != nil {
		t.Fatalf("explicit register: %v", err)
	}
	t.Cleanup(func() { p2pHost.unregister(explicit) })

	mesh, err := RegisterMeshRoute([]string{keyA, keyB, keyC})
	if err != nil {
		t.Fatalf("RegisterMeshRoute: %v", err)
	}
	t.Cleanup(func() { _ = mesh.Close() })

	got := mesh.Peers()
	slices.Sort(got)
	if !slices.Equal(got, []string{keyA, keyB}) {
		t.Fatalf("mesh peers = %v, want [%s %s] (C is explicitly held)", got, keyA, keyB)
	}

	inbound, far := peerPipe(keyA)
	defer far.Close()
	p2pHost.dispatch(inbound)
	conn, err := mesh.Accept()
	if err != nil {
		t.Fatalf("mesh Accept: %v", err)
	}
	_ = conn.Close()
}

func TestExplicitRoutePreemptsMesh(t *testing.T) {
	const key = "mesh-preempt-key"
	mesh, err := RegisterMeshRoute([]string{key})
	if err != nil {
		t.Fatalf("RegisterMeshRoute: %v", err)
	}
	t.Cleanup(func() { _ = mesh.Close() })
	preempts := 0
	mesh.SetPreempt(func() { preempts++ })

	explicit, err := p2pHost.register([]string{key})
	if err != nil {
		t.Fatalf("explicit register: %v", err)
	}
	t.Cleanup(func() { p2pHost.unregister(explicit) })

	if got := mesh.Peers(); len(got) != 0 {
		t.Fatalf("mesh kept a preempted key: %v", got)
	}
	if preempts != 1 {
		t.Fatalf("preempt callback ran %d times, want 1", preempts)
	}

	inbound, far := peerPipe(key)
	defer far.Close()
	p2pHost.dispatch(inbound)
	conn, err := explicit.Accept()
	if err != nil {
		t.Fatalf("explicit Accept: %v", err)
	}
	_ = conn.Close()
}

func TestMeshReclaimsAfterExplicitRemoved(t *testing.T) {
	const key = "mesh-reclaim-key"
	mesh, err := RegisterMeshRoute([]string{key})
	if err != nil {
		t.Fatalf("RegisterMeshRoute: %v", err)
	}
	t.Cleanup(func() { _ = mesh.Close() })

	explicit, err := p2pHost.register([]string{key})
	if err != nil {
		t.Fatalf("explicit register: %v", err)
	}
	p2pHost.unregister(explicit)

	claimed, err := mesh.Reconcile([]string{key})
	if err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if !slices.Equal(claimed, []string{key}) {
		t.Fatalf("reclaimed = %v, want [%s]", claimed, key)
	}
}

func TestMeshKnownKeyIsNotPending(t *testing.T) {
	const known, unknown = "mesh-known-key", "mesh-unknown-key"
	mesh, err := RegisterMeshRoute([]string{known})
	if err != nil {
		t.Fatalf("RegisterMeshRoute: %v", err)
	}
	t.Cleanup(func() { _ = mesh.Close() })
	t.Cleanup(func() { p2pHost.dismissPending(unknown) })

	p2pHost.notePending(known)
	if got := p2pHost.pendingSnapshot(); len(got) != 0 {
		t.Fatalf("mesh-known key appeared as pending: %+v", got)
	}
	p2pHost.notePending(unknown)
	got := p2pHost.pendingSnapshot()
	if len(got) != 1 || got[0].Key != unknown {
		t.Fatalf("unknown key pending = %+v, want %s", got, unknown)
	}
}

// TestP2PHostGraceKeepsHostAcrossRestart: a tun entrypoint save closes the old
// run before starting the new one. Tearing the shared host down on that gap
// throws away the relay registration and makes the replacement wait through a
// relay blackhole. A short grace period lets the replacement reuse the host.
func TestP2PHostGraceKeepsHostAcrossRestart(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: "wss://127.0.0.1:1/derp", Direct: &directOff}}})
	t.Cleanup(func() {
		p2pHost.mu.Lock()
		p2pHost.cancelTeardownLocked()
		p2pHost.teardownLocked()
		p2pHost.mu.Unlock()
	})

	oldGrace := p2pHostTeardownGrace
	p2pHostTeardownGrace = 50 * time.Millisecond
	t.Cleanup(func() { p2pHostTeardownGrace = oldGrace })

	first := NewP2PTunnel(IDOption("grace-first"), EndpointOption("127.0.0.1:9"), PeersOption(testPeerKey))
	if err := first.Run(); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	p2pHost.mu.Lock()
	host := p2pHost.host
	p2pHost.mu.Unlock()
	if host == nil {
		t.Fatal("first run did not start a host")
	}
	if err := first.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}

	p2pHost.mu.Lock()
	still := p2pHost.host
	refs := p2pHost.refs
	p2pHost.mu.Unlock()
	if still != host || refs != 0 {
		t.Fatalf("host after release = %p refs=%d, want the same host with zero refs", still, refs)
	}
	if P2PHostRunning() {
		t.Fatal("P2PHostRunning reported a stopped host as running")
	}

	second := NewP2PTunnel(IDOption("grace-second"), EndpointOption("127.0.0.1:9"), PeersOption(testPeerKey))
	if err := second.Run(); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	p2pHost.mu.Lock()
	reused := p2pHost.host
	refs = p2pHost.refs
	p2pHost.mu.Unlock()
	if reused != host || refs != 1 {
		t.Fatalf("host after re-acquire = %p refs=%d, want the original host with one ref", reused, refs)
	}
	if !P2PHostRunning() {
		t.Fatal("P2PHostRunning did not see the re-acquired host")
	}
	if err := second.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		p2pHost.mu.Lock()
		gone := p2pHost.host == nil
		p2pHost.mu.Unlock()
		if gone {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("host was not torn down after the grace period")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestP2PHostSnapshotIsOneReading: the status and the "is it live" answer come
// from the same host, or from none.
//
// A pair of independent reads is what this exists to prevent. A settings change
// or an identity reset tears the host down and builds another; a caller that
// read the status and then asked "is a host running?" got yes for the
// replacement while holding the dead host's snapshot, and a closed host's zero
// relay state then reads as an outage that never happened. So the failure is
// interleaved deliberately: the host is swapped between the read and the check.
func TestP2PHostSnapshotIsOneReading(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	// No host at all: no answer, and nothing fabricated.
	if _, ok := P2PHostSnapshot(); ok {
		t.Fatal("P2PHostSnapshot answered with no host running")
	}
	if st := P2PHostStatus(); st.RelayConnected {
		t.Fatalf("P2PHostStatus with no host = %+v, want the zero value", st)
	}

	// The real acquisition path, so the host under test is a real one: a p2p
	// tunnel's Run takes a reference and starts it.
	cfg.Set(&cfg.Config{Settings: &cfg.Settings{P2P: &cfg.P2PSettings{Derp: "wss://127.0.0.1:1/derp", Direct: &directOff}}})
	tn := NewP2PTunnel(IDOption("snapshot-host"), EndpointOption("127.0.0.1:9"), PeersOption(testPeerKey))
	if err := tn.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	t.Cleanup(func() { _ = tn.Close() })

	if _, ok := P2PHostSnapshot(); !ok {
		t.Fatal("P2PHostSnapshot refused a host that is up")
	}

	// The interleaving the re-check exists for: the host is replaced after its
	// status was read. The status now belongs to a host nobody holds, and
	// reporting it — with the replacement's running flag — is how a healthy new
	// host came to be shown as unreachable. The answer must be "ask again".
	prev := afterHostStatusRead
	afterHostStatusRead = func() {
		p2pHost.mu.Lock()
		p2pHost.teardownLocked()
		p2pHost.mu.Unlock()
		afterHostStatusRead = nil
	}
	t.Cleanup(func() { afterHostStatusRead = prev })

	if _, ok := P2PHostSnapshot(); ok {
		t.Fatal("P2PHostSnapshot answered from a host that had been replaced")
	}
	if st := P2PHostStatus(); st.RelayConnected {
		t.Fatalf("P2PHostStatus after teardown = %+v, want the zero value", st)
	}
}
