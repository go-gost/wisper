package entrypoint

import (
	"bytes"
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"

	"github.com/go-gost/core/listener"
	"github.com/go-gost/p2p/endpoint"
	cfg "github.com/go-gost/wisper/config"
	tp "github.com/go-gost/wisper/tunnel"
	xconfig "github.com/go-gost/x/config"
	"github.com/go-gost/x/registry"
)

// newTestNode is the node init assembles: the seed ChainConfig, whose connector
// still carries the tunnel's own metadata.
func newTestNode() *xconfig.NodeConfig {
	return tp.ChainConfig("chain-id", "chain-name", "off").Hops[0].Nodes[0]
}

// TestApplyUpstreamP2PKeepsTodayShape pins the p2p shape: the peer key is the
// address, the connector is relay over the tunnel's plain tcp stream, and the
// p2p provider is the only marker added. The tunnel's own metadata moves from
// the replaced connector onto the node instead of going away with it.
func TestApplyUpstreamP2PKeepsTodayShape(t *testing.T) {
	node := newTestNode()
	applyUpstream(node, testPeerKey, "tungo-ep-x", nil)

	if node.Addr != testPeerKey {
		t.Errorf("node addr = %q, want the peer key", node.Addr)
	}
	if node.Connector == nil || node.Connector.Type != "relay" {
		t.Errorf("connector = %+v, want type relay", node.Connector)
	}
	if node.Connector != nil && node.Connector.Auth != nil {
		t.Errorf("connector auth = %+v, want none over p2p", node.Connector.Auth)
	}
	if node.Dialer == nil || node.Dialer.Type != "tcp" {
		t.Errorf("dialer = %+v, want type tcp", node.Dialer)
	}
	if node.Dialer != nil && node.Dialer.TLS != nil {
		t.Errorf("dialer TLS = %+v, want none over p2p", node.Dialer.TLS)
	}
	if got := node.Metadata["p2p"]; got != "tungo-ep-x" {
		t.Errorf("metadata p2p = %v, want tungo-ep-x", got)
	}
	if got := node.Metadata["tunnel.id"]; got != "chain-id" {
		t.Errorf("metadata tunnel.id = %v, want chain-id: the node still belongs to this tunnel", got)
	}
	if got := node.Metadata["record.mode"]; got != "off" {
		t.Errorf("metadata record.mode = %v, want off", got)
	}
	for _, key := range []string{"ws.host", "ws.path"} {
		if got, ok := node.Metadata[key]; ok {
			t.Errorf("metadata %s = %v over p2p, want absent", key, got)
		}
		if node.Dialer != nil {
			if got, ok := node.Dialer.Metadata[key]; ok {
				t.Errorf("dialer metadata %s = %v over p2p, want absent", key, got)
			}
		}
	}
}

func TestApplyUpstreamDirectMatrix(t *testing.T) {
	cases := []struct {
		name       string
		up         *tp.UpstreamOptions
		wantDialer string
		wantTLS    *xconfig.TLSConfig
		wantWSPath string
		wantWSHost string
		wantAuth   *xconfig.AuthConfig
	}{
		{
			name:       "relay over tcp",
			up:         &tp.UpstreamOptions{Addr: "relay.example.com:9000"},
			wantDialer: "tcp",
		},
		{
			name:       "relay over tls verifies by default",
			up:         &tp.UpstreamOptions{Addr: "relay.example.com:443", Transport: "tls", ServerName: "sni.example.com"},
			wantDialer: "tls",
			wantTLS:    &xconfig.TLSConfig{Secure: true, ServerName: "sni.example.com"},
		},
		{
			name:       "relay over tls can skip verification",
			up:         &tp.UpstreamOptions{Addr: "relay.example.com:443", Transport: "tls", Insecure: true},
			wantDialer: "tls",
			wantTLS:    &xconfig.TLSConfig{Secure: false},
		},
		{
			name:       "relay over ws keeps the default path",
			up:         &tp.UpstreamOptions{Addr: "relay.example.com:80", Transport: "ws"},
			wantDialer: "ws",
			wantWSPath: "/ws",
		},
		{
			name:       "relay over ws carries the server name as the host header",
			up:         &tp.UpstreamOptions{Addr: "relay.example.com:80", Transport: "ws", ServerName: "sni.example.com"},
			wantDialer: "ws",
			wantWSPath: "/ws",
			wantWSHost: "sni.example.com",
		},
		{
			name:       "relay over wss",
			up:         &tp.UpstreamOptions{Addr: "relay.example.com:443", Transport: "wss"},
			wantDialer: "wss",
			wantTLS:    &xconfig.TLSConfig{Secure: true},
			wantWSPath: "/ws",
		},
		{
			name:       "credentials authenticate the relay request",
			up:         &tp.UpstreamOptions{Addr: "relay.example.com:9000", Username: "bob", Password: "secret"},
			wantDialer: "tcp",
			wantAuth:   &xconfig.AuthConfig{Username: "bob", Password: "secret"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node := newTestNode()
			applyUpstream(node, "", "tungo-ep-x", tc.up)

			if node.Addr != tc.up.Addr {
				t.Errorf("node addr = %q, want %q", node.Addr, tc.up.Addr)
			}
			if node.Connector == nil || node.Connector.Type != "relay" {
				t.Fatalf("connector = %+v, want type relay", node.Connector)
			}
			if got := node.Connector.Auth; !sameAuth(got, tc.wantAuth) {
				t.Errorf("connector auth = %+v, want %+v", got, tc.wantAuth)
			}
			if node.Dialer == nil || node.Dialer.Type != tc.wantDialer {
				t.Fatalf("dialer = %+v, want type %s", node.Dialer, tc.wantDialer)
			}
			if got := node.Dialer.TLS; !sameTLS(got, tc.wantTLS) {
				t.Errorf("dialer TLS = %+v, want %+v", got, tc.wantTLS)
			}
			// The ws dialer reads its own metadata, not the node's.
			if got, _ := node.Dialer.Metadata["ws.path"].(string); got != tc.wantWSPath {
				t.Errorf("dialer metadata ws.path = %q, want %q", got, tc.wantWSPath)
			}
			if got, _ := node.Dialer.Metadata["ws.host"].(string); got != tc.wantWSHost {
				t.Errorf("dialer metadata ws.host = %q, want %q", got, tc.wantWSHost)
			}
			for _, key := range []string{"ws.path", "ws.host"} {
				if got, ok := node.Metadata[key]; ok {
					t.Errorf("node metadata %s = %v: the ws dialer never reads it", key, got)
				}
			}
			if _, ok := node.Metadata["p2p"]; ok {
				t.Errorf("metadata p2p present on a direct upstream: %v", node.Metadata["p2p"])
			}
			// The replaced connector's metadata still belongs to the node.
			if got := node.Metadata["tunnel.id"]; got != "chain-id" {
				t.Errorf("metadata tunnel.id = %v, want chain-id", got)
			}
		})
	}
}

func sameAuth(a, b *xconfig.AuthConfig) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sameTLS(a, b *xconfig.TLSConfig) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Secure == b.Secure && a.ServerName == b.ServerName
}

// TestTungoInitRequiresPeerOrUpstream: an entrypoint must say which exit it
// uses. Without either there is nothing to assemble, and the start refuses
// before the device, the registry and the shared host are touched.
func TestTungoInitRequiresPeerOrUpstream(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{})

	const id = "tungo-no-exit"
	tungoCleanup(t, id)

	s := NewTungoEntryPoint(tp.IDOption(id), tp.NetOption("10.10.0.2/24")).(*tungoEntryPoint)
	err := s.init()
	if err == nil {
		t.Fatal("init without a peer or an upstream = nil, want a failure")
	}
	if want := "upstream.addr is required without a peer"; err.Error() != want {
		t.Fatalf("init error = %q, want %q", err, want)
	}
	if s.config != nil {
		t.Error("an exitless init assembled a config")
	}
	_ = s.Close()
}

// TestTungoInitRejectsTransportWithPeer: over p2p the transport is fixed, and a
// value that would be silently ignored is refused instead.
func TestTungoInitRejectsTransportWithPeer(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{})

	const id = "tungo-p2p-transport"
	tungoCleanup(t, id)

	s := NewTungoEntryPoint(
		tp.IDOption(id),
		tp.PeerOption(testPeerKey),
		tp.NetOption("10.10.0.2/24"),
		tp.UpstreamOption(&tp.UpstreamOptions{Transport: tp.UpstreamTransportTLS}),
	).(*tungoEntryPoint)

	err := s.init()
	if err == nil {
		t.Fatal("init with peer + tls = nil, want a failure")
	}
	if want := "upstream is fixed to relay+tcp over p2p: leave upstream empty"; err.Error() != want {
		t.Fatalf("init error = %q, want %q", err, want)
	}
	_ = s.Close()
}

// TestTungoPeerlessRunSkipsP2PHost: without a peer the entrypoint has no p2p
// identity — no key file read, no relay/DERP connection, no provider name. The
// start reaches the device step and fails there, which is the proof it got that
// far without touching the shared host.
func TestTungoPeerlessRunSkipsP2PHost(t *testing.T) {
	tungoRunConfig(t)

	const id = "tungo-direct-no-host"
	tungoCleanup(t, id)

	var acquired atomic.Int32
	orig := acquireP2PHost
	acquireP2PHost = func(context.Context) (*endpoint.Endpoint, error) {
		acquired.Add(1)
		return nil, errors.New("the direct path must not acquire the shared host")
	}
	t.Cleanup(func() { acquireP2PHost = orig })

	ep := NewTungoEntryPoint(
		tp.IDOption(id),
		tp.NetOption("10.10.100.250/32"),
		tp.RulesOption("0.0.0.0/0", "::/0"),
		tp.UpstreamOption(&tp.UpstreamOptions{Addr: "127.0.0.1:1"}),
	)
	s := ep.(*tungoEntryPoint)
	t.Cleanup(func() { _ = ep.Close() })

	deviceErr := errors.New("tungo: no device fd")
	useDeviceListener(t, func(...listener.Option) listener.Listener {
		return &failingDeviceListener{err: deviceErr}
	})

	err := s.Run()
	if !errors.Is(err, deviceErr) {
		t.Fatalf("Run error = %v, want the device failure", err)
	}
	if got := acquired.Load(); got != 0 {
		t.Errorf("the shared host was acquired %d times, want 0 for a direct upstream", got)
	}
	if registry.P2PRegistry().IsRegistered("tungo-ep-" + id) {
		t.Error("a direct entrypoint registered a p2p provider")
	}
	if tp.P2PHostRunning() {
		t.Error("a direct entrypoint started the shared p2p host")
	}
}

// TestTungoP2PRunAcquiresHost: with a peer the host is the data path, so the
// start asks for it before anything else and reports its failure.
func TestTungoP2PRunAcquiresHost(t *testing.T) {
	tungoRunConfig(t)

	const id = "tungo-p2p-acquires"
	tungoCleanup(t, id)

	acquireErr := errors.New("shared host unavailable")
	var acquired atomic.Int32
	orig := acquireP2PHost
	acquireP2PHost = func(context.Context) (*endpoint.Endpoint, error) {
		acquired.Add(1)
		return nil, acquireErr
	}
	t.Cleanup(func() { acquireP2PHost = orig })

	ep := NewTungoEntryPoint(
		tp.IDOption(id),
		tp.PeerOption(testPeerKey),
		tp.NetOption("10.10.100.250/32"),
	)
	s := ep.(*tungoEntryPoint)
	t.Cleanup(func() { _ = ep.Close() })

	err := s.Run()
	if !errors.Is(err, acquireErr) {
		t.Fatalf("Run error = %v, want the host failure", err)
	}
	if got := acquired.Load(); got != 1 {
		t.Errorf("the shared host was acquired %d times, want 1", got)
	}
}

// TestTungoUpstreamRoundTrip: the upstream is part of the saved entrypoint, so
// a restart — or a reload after the process was down — reads it back. A field
// that survives only in memory comes back empty, and a direct entrypoint then
// has no exit at all and refuses to start.
func TestTungoUpstreamRoundTrip(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{})

	const id = "tungo-upstream-roundtrip"
	tungoCleanup(t, id)
	for i := Count() - 1; i >= 0; i-- {
		Delete(GetIndex(i).ID())
	}
	t.Cleanup(func() {
		for i := Count() - 1; i >= 0; i-- {
			Delete(GetIndex(i).ID())
		}
	})

	up := &tp.UpstreamOptions{
		Addr:       "relay.example.com:443",
		Transport:  tp.UpstreamTransportWSS,
		ServerName: "sni.example.com",
		Insecure:   true,
		Path:       "/custom",
		Username:   "bob",
		Password:   "secret",
	}
	ep := NewTungoEntryPoint(
		tp.IDOption(id),
		tp.NetOption("10.10.100.250/32"),
		tp.UpstreamOption(up),
	)
	Add(ep)
	if err := ep.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := SaveConfig(); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	saved := cfg.Get().EntryPoints
	if len(saved) != 1 {
		t.Fatalf("saved %d entrypoints, want 1", len(saved))
	}
	if saved[0].Upstream == nil {
		t.Fatal("the upstream was dropped on save")
	}
	if got := saved[0].Upstream; *got != (cfg.Upstream{
		Addr:       up.Addr,
		Transport:  up.Transport,
		ServerName: up.ServerName,
		Insecure:   up.Insecure,
		Path:       up.Path,
		Username:   up.Username,
		Password:   up.Password,
	}) {
		t.Fatalf("persisted upstream = %+v, want %+v", *got, *up)
	}

	raw, err := os.ReadFile("wisper.yaml")
	if err != nil {
		t.Fatalf("read back the config: %v", err)
	}
	for _, key := range []string{"upstream:", "server_name: sni.example.com", "path: /custom"} {
		if !bytes.Contains(raw, []byte(key)) {
			t.Errorf("wisper.yaml carries no %q:\n%s", key, raw)
		}
	}

	// Load it the way a restart does. The saved entrypoint is stopped, so the
	// load rebuilds the object without starting a device.
	Delete(id)
	LoadConfig()
	loaded := Get(id)
	if loaded == nil {
		t.Fatal("LoadConfig restored no entrypoint")
	}
	got := loaded.Options().Upstream
	if got == nil {
		t.Fatal("loaded Upstream = nil")
	}
	if *got != *up {
		t.Fatalf("loaded upstream = %+v, want %+v", *got, *up)
	}
}

// TestTungoEndpointPrefersPeer: the endpoint a list shows is where the entrypoint
// reaches its exit — the peer key over p2p, the relay address otherwise, and
// nothing when neither is configured.
func TestTungoEndpointPrefersPeer(t *testing.T) {
	withPeer := NewTungoEntryPoint(
		tp.PeerOption(testPeerKey),
		tp.UpstreamOption(nil),
	).(*tungoEntryPoint)
	if got := withPeer.Endpoint(); got != testPeerKey {
		t.Errorf("Endpoint() = %q, want the peer key", got)
	}

	direct := NewTungoEntryPoint(
		tp.UpstreamOption(&tp.UpstreamOptions{Addr: "relay.example.com:9000"}),
	).(*tungoEntryPoint)
	if got := direct.Endpoint(); got != "relay.example.com:9000" {
		t.Errorf("Endpoint() = %q, want the upstream address", got)
	}

	empty := NewTungoEntryPoint().(*tungoEntryPoint)
	if got := empty.Endpoint(); got != "" {
		t.Errorf("Endpoint() = %q, want empty", got)
	}
}

// TestTungoOptionsCopyUpstream: Options hands out a copy, so a caller (the API
// building an update) cannot rewrite a live entrypoint's upstream through it.
func TestTungoOptionsCopyUpstream(t *testing.T) {
	s := NewTungoEntryPoint(
		tp.UpstreamOption(&tp.UpstreamOptions{Addr: "relay.example.com:9000"}),
	).(*tungoEntryPoint)

	opts := s.Options()
	if opts.Upstream == nil {
		t.Fatal("Options().Upstream = nil")
	}
	opts.Upstream.Addr = "changed.example.com:9000"
	if got := s.Options().Upstream.Addr; got != "relay.example.com:9000" {
		t.Fatalf("the live upstream changed to %q through the returned copy", got)
	}
}
