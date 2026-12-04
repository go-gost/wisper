package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-gost/wisper/tunnel"
	"github.com/go-gost/wisper/tunnel/entrypoint"
)

// validPeerKey is a well-formed peer key: base64 (raw url) of 32 bytes.
const validPeerKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// validDirectTungo is a request the validator accepts: a device and a direct
// relay upstream.
func validDirectTungo() *entrypointCreateRequest {
	return &entrypointCreateRequest{
		Type: entrypoint.TungoEntryPoint,
		Name: "phone",
		Net:  "10.10.100.250/32",
		Upstream: &upstreamRequest{
			Addr:       "relay.example.com:9000",
			Transport:  "tcp",
			ServerName: "",
		},
	}
}

func TestValidateEntryPointRequestUpstream(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*entrypointCreateRequest)
		wantErr string
	}{
		{
			name:    "neither peer nor upstream",
			mutate:  func(r *entrypointCreateRequest) { r.Upstream = nil },
			wantErr: "upstream.addr is required without a peer",
		},
		{
			name: "peer and upstream together",
			mutate: func(r *entrypointCreateRequest) {
				r.Peer = validPeerKey
			},
			wantErr: "peer and upstream.addr are mutually exclusive",
		},
		{
			name: "unknown transport",
			mutate: func(r *entrypointCreateRequest) {
				r.Upstream.Transport = "quic"
			},
			wantErr: `upstream.transport "quic" is not one of tcp|tls|ws|wss`,
		},
		{
			name: "path without a leading slash",
			mutate: func(r *entrypointCreateRequest) {
				r.Upstream.Transport = "ws"
				r.Upstream.Path = "ws"
			},
			wantErr: "upstream.path must start with /",
		},
		{
			name: "p2p with a transport choice",
			mutate: func(r *entrypointCreateRequest) {
				r.Peer = validPeerKey
				r.Upstream = &upstreamRequest{Transport: "tls"}
			},
			wantErr: "upstream is fixed to relay+tcp over p2p: leave upstream empty",
		},
		{
			name: "direct with the p2p-only mesh switch",
			mutate: func(r *entrypointCreateRequest) {
				direct := true
				r.Direct = &direct
			},
			wantErr: "direct applies to p2p entrypoints",
		},
		{
			name: "direct with a p2p-only block list",
			mutate: func(r *entrypointCreateRequest) {
				blocked := []string{validPeerKey}
				r.BlockedPeers = &blocked
			},
			wantErr: "blocked_peers applies to p2p entrypoints",
		},
		{
			name: "direct with a hub-side share list",
			mutate: func(r *entrypointCreateRequest) {
				r.ShareLAN = "192.168.0.0/16"
			},
			wantErr: "share_lan applies to tun entrypoints",
		},
		{
			name:   "direct relay over tcp",
			mutate: func(*entrypointCreateRequest) {},
		},
		{
			name: "direct relay over wss",
			mutate: func(r *entrypointCreateRequest) {
				r.Upstream.Transport = "wss"
				r.Upstream.ServerName = "sni.example.com"
				r.Upstream.Insecure = true
			},
		},
		{
			name: "p2p with an empty block",
			mutate: func(r *entrypointCreateRequest) {
				r.Peer = validPeerKey
				r.Upstream = nil
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validDirectTungo()
			tc.mutate(req)
			err := validateEntryPointRequest(req.Type, req)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("validateEntryPointRequest = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("validateEntryPointRequest = nil, want %q", tc.wantErr)
			}
			if err.Error() != tc.wantErr {
				t.Fatalf("validateEntryPointRequest = %q, want %q", err, tc.wantErr)
			}
		})
	}
}

// TestValidateTungoSplitDNSOnlyOverP2P: the hub's resolver is the split's DNS
// only when the split rides a p2p tunnel to that hub. A direct upstream has no
// hub resolver, and an unreachable one is worse than none.
func TestValidateTungoSplitDNSOnlyOverP2P(t *testing.T) {
	direct := validDirectTungo()
	if err := validateEntryPointRequest(direct.Type, direct); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if direct.DNS != "" {
		t.Errorf("a direct split got dns = %q, want empty (the phone's own resolver)", direct.DNS)
	}
	if direct.Routes != catchAllV4+", "+catchAllV6 {
		t.Errorf("routes = %q, want both catch-alls", direct.Routes)
	}

	p2p := &entrypointCreateRequest{
		Type: entrypoint.TungoEntryPoint,
		Name: "phone",
		Net:  "10.10.100.250/32",
		Peer: validPeerKey,
	}
	if err := validateEntryPointRequest(p2p.Type, p2p); err != nil {
		t.Fatalf("validate p2p: %v", err)
	}
	if p2p.DNS != tungoDefaultDNS {
		t.Errorf("a p2p split got dns = %q, want %q", p2p.DNS, tungoDefaultDNS)
	}
}

func strPtr(s string) *string { return &s }

// TestResolveUpdateRequestCarryForward: a full PUT still has to say what an
// omitted field means. The rules list is a live object; the p2p-only fields
// belong to the old mode and survive only while the request stays in it; an
// omitted password means "keep", because the response never echoes it.
func TestResolveUpdateRequestCarryForward(t *testing.T) {
	oldUpstream := &tunnel.UpstreamOptions{
		Addr:      "relay.example.com:9000",
		Transport: tunnel.UpstreamTransportTCP,
		Username:  "bob",
		Password:  "secret",
	}
	// The two modes are separate objects in practice: a p2p entrypoint has no
	// upstream and a direct one has no peer.
	p2pOld := tunnel.Options{
		ID:           "ep1",
		Peer:         validPeerKey,
		Rules:        []string{"example.com"},
		Direct:       true,
		BlockedPeers: []string{"bG9ja2Vk"},
	}
	directOld := tunnel.Options{
		ID:       "ep1",
		Rules:    []string{"example.com"},
		Upstream: oldUpstream,
	}

	t.Run("omitted upstream keeps the old one and its secret", func(t *testing.T) {
		req := &entrypointCreateRequest{Type: entrypoint.TungoEntryPoint}
		resolveUpdateRequest(directOld, req)
		if req.Upstream == nil {
			t.Fatal("Upstream = nil, want the old block kept")
		}
		if req.Upstream.Addr != oldUpstream.Addr {
			t.Errorf("addr = %q, want %q", req.Upstream.Addr, oldUpstream.Addr)
		}
		if req.Upstream.Password == nil || *req.Upstream.Password != "secret" {
			t.Errorf("password = %v, want the old secret kept", req.Upstream.Password)
		}
		if req.Rules == nil || len(*req.Rules) != 1 {
			t.Errorf("Rules = %v, want the old list kept", req.Rules)
		}

	})

	t.Run("p2p-only fields are carried while the entrypoint stays on p2p", func(t *testing.T) {
		req := &entrypointCreateRequest{Type: entrypoint.TungoEntryPoint, Peer: validPeerKey}
		resolveUpdateRequest(p2pOld, req)
		if req.Upstream != nil {
			t.Errorf("Upstream = %+v, want none on the p2p path", *req.Upstream)
		}
		if req.Direct == nil || !*req.Direct {
			t.Error("Direct was not carried over while the entrypoint stays on p2p")
		}
		if req.BlockedPeers == nil || len(*req.BlockedPeers) != 1 {
			t.Error("BlockedPeers was not carried over while the entrypoint stays on p2p")
		}
	})

	t.Run("omitted password keeps the old secret", func(t *testing.T) {
		req := &entrypointCreateRequest{
			Type:     entrypoint.TungoEntryPoint,
			Upstream: &upstreamRequest{Addr: oldUpstream.Addr, Transport: "tcp", Username: "bob"},
		}
		resolveUpdateRequest(directOld, req)
		if req.Upstream.Password == nil || *req.Upstream.Password != "secret" {
			t.Fatalf("password = %v, want the old secret kept", req.Upstream.Password)
		}
	})

	t.Run("an explicit empty password clears it", func(t *testing.T) {
		req := &entrypointCreateRequest{
			Type:     entrypoint.TungoEntryPoint,
			Upstream: &upstreamRequest{Addr: oldUpstream.Addr, Password: strPtr("")},
		}
		resolveUpdateRequest(directOld, req)
		if req.Upstream.Password == nil || *req.Upstream.Password != "" {
			t.Fatalf("password = %v, want it cleared", req.Upstream.Password)
		}
	})

	t.Run("a new username does not inherit the old secret", func(t *testing.T) {
		req := &entrypointCreateRequest{
			Type:     entrypoint.TungoEntryPoint,
			Upstream: &upstreamRequest{Addr: oldUpstream.Addr, Username: "alice"},
		}
		resolveUpdateRequest(directOld, req)
		if req.Upstream.Password != nil {
			t.Fatalf("password = %q, want none for a different user", *req.Upstream.Password)
		}
	})

	t.Run("switching to a direct upstream drops the p2p-only fields", func(t *testing.T) {
		req := validDirectTungo()
		resolveUpdateRequest(p2pOld, req)
		if req.Direct != nil {
			t.Error("Direct was carried into a direct entrypoint")
		}
		if req.BlockedPeers != nil {
			t.Error("BlockedPeers was carried into a direct entrypoint")
		}
		if req.Rules == nil {
			t.Error("Rules was not carried over: it belongs to the split, not to the mode")
		}
	})

	t.Run("switching a direct entrypoint back to p2p drops the stored upstream", func(t *testing.T) {
		// A stored upstream must not block the way back: the peer path has no
		// upstream at all, and the form hides the field once a peer is typed.
		req := &entrypointCreateRequest{
			Type: entrypoint.TungoEntryPoint,
			Name: "phone",
			Net:  "10.10.100.250/32",
			Peer: validPeerKey,
		}
		resolveUpdateRequest(directOld, req)
		if req.Upstream != nil {
			t.Fatalf("Upstream = %+v, want the stored block dropped for a peer", *req.Upstream)
		}
		if err := validateEntryPointRequest(req.Type, req); err != nil {
			t.Fatalf("validate after switching back to p2p: %v", err)
		}
	})

	t.Run("an explicitly supplied upstream still conflicts with a peer", func(t *testing.T) {
		req := &entrypointCreateRequest{
			Type:     entrypoint.TungoEntryPoint,
			Name:     "phone",
			Net:      "10.10.100.250/32",
			Peer:     validPeerKey,
			Upstream: &upstreamRequest{Addr: "relay.example.com:9000"},
		}
		resolveUpdateRequest(tunnel.Options{}, req)
		err := validateEntryPointRequest(req.Type, req)
		if err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
			t.Fatalf("validate = %v, want the mutual-exclusion error", err)
		}
	})
}

func TestToOptionsMapsUpstream(t *testing.T) {
	req := validDirectTungo()
	req.Upstream = &upstreamRequest{
		Addr:       "relay.example.com:443",
		Transport:  "wss",
		ServerName: "sni.example.com",
		Insecure:   true,
		Path:       "/custom",
		Username:   "bob",
		Password:   strPtr("secret"),
	}

	var opts tunnel.Options
	for _, opt := range req.toOptions() {
		opt(&opts)
	}
	got := opts.Upstream
	if got == nil {
		t.Fatal("Options.Upstream = nil")
	}
	want := tunnel.UpstreamOptions{
		Addr:       "relay.example.com:443",
		Transport:  tunnel.UpstreamTransportWSS,
		ServerName: "sni.example.com",
		Insecure:   true,
		Path:       "/custom",
		Username:   "bob",
		Password:   "secret",
	}
	if *got != want {
		t.Fatalf("Options.Upstream = %+v, want %+v", *got, want)
	}

	req.Upstream = nil
	var plain tunnel.Options
	for _, opt := range req.toOptions() {
		opt(&plain)
	}
	if plain.Upstream != nil {
		t.Fatalf("a request without an upstream produced %+v", plain.Upstream)
	}
}

// TestEntrypointResponseUpstream: the response carries where the entrypoint
// dials and whether a secret is stored, never the secret itself.
func TestEntrypointResponseUpstream(t *testing.T) {
	ep := entrypoint.NewTungoEntryPoint(
		tunnel.IDOption("ep-upstream-response"),
		tunnel.NameOption("phone"),
		tunnel.NetOption("10.10.100.250/32"),
		tunnel.UpstreamOption(&tunnel.UpstreamOptions{
			Addr:      "relay.example.com:9000",
			Transport: tunnel.UpstreamTransportTLS,
			Password:  "secret",
		}),
	)
	t.Cleanup(func() { _ = ep.Close() })

	resp := toTunnelResponse(ep)
	if resp.Options.Upstream == nil {
		t.Fatal("options.upstream = nil")
	}
	got := resp.Options.Upstream
	if got.Addr != "relay.example.com:9000" || got.Transport != "tls" {
		t.Errorf("upstream = %+v, want the relay address over tls", *got)
	}
	if !got.HasPassword {
		t.Error("has_password = false, want true")
	}
	if resp.Endpoint != "relay.example.com:9000" {
		t.Errorf("endpoint = %q, want the upstream address", resp.Endpoint)
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(strings.ToLower(string(raw)), "secret") {
		t.Fatalf("the response echoes the upstream password:\n%s", raw)
	}

	p2p := entrypoint.NewTungoEntryPoint(
		tunnel.IDOption("ep-upstream-p2p"),
		tunnel.PeerOption(validPeerKey),
		tunnel.NetOption("10.10.100.250/32"),
	)
	t.Cleanup(func() { _ = p2p.Close() })
	if got := toTunnelResponse(p2p).Options.Upstream; got != nil {
		t.Errorf("a p2p entrypoint reported an upstream: %+v", *got)
	}
}
