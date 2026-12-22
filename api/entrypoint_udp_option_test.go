package api

import (
	"testing"

	"github.com/go-gost/wisper/tunnel"
	"github.com/go-gost/wisper/tunnel/entrypoint"
)

func boolValue(p *bool) bool {
	if p == nil {
		return true
	}
	return *p
}

func TestEntrypointUDPOptionMapping(t *testing.T) {
	for _, tc := range []struct {
		name    string
		udp     *bool
		wantOff bool
	}{
		{"default", nil, false},
		{"explicit on", boolPointer(true), false},
		{"explicit off", boolPointer(false), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := validDirectTungo()
			req.UDP = tc.udp
			var opts tunnel.Options
			for _, opt := range req.toOptions() {
				opt(&opts)
			}
			if opts.DisableUDP != tc.wantOff {
				t.Fatalf("DisableUDP = %v, want %v", opts.DisableUDP, tc.wantOff)
			}
		})
	}
}

func TestEntrypointUDPUpdateKeepsStoredValue(t *testing.T) {
	old := tunnel.Options{DisableUDP: true}
	req := validDirectTungo()
	resolveUpdateRequest(old, req)
	if req.UDP == nil || *req.UDP {
		t.Fatalf("resolved udp = %v, want false", req.UDP)
	}

	reqOn := validDirectTungo()
	resolveUpdateRequest(tunnel.Options{}, reqOn)
	if !boolValue(reqOn.UDP) {
		t.Fatalf("resolved udp = false, want true")
	}
}

func TestEntrypointUDPRejectedOnOtherTypes(t *testing.T) {
	req := &entrypointCreateRequest{
		Type: entrypoint.TunEntryPoint,
		Name: "spoke",
		Net:  "10.10.100.250/32",
		Peer: validPeerKey,
	}
	req.UDP = boolPointer(false)
	err := validateEntryPointRequest(req.Type, req)
	if err == nil || err.Error() != "udp applies to tungo entrypoints" {
		t.Fatalf("validate = %v, want udp applies to tungo entrypoints", err)
	}
}

func TestEntrypointUDPResponse(t *testing.T) {
	ep := entrypoint.NewByType(entrypoint.TungoEntryPoint,
		tunnel.IDOption("tungo-udp-resp"),
		tunnel.PeerOption(validPeerKey),
		tunnel.NetOption("10.10.100.250/32"),
		tunnel.UDPOption(false),
	)
	if ep == nil {
		t.Fatal("NewByType returned nil")
	}
	_ = ep.Close()
	resp := toTunnelResponse(ep)
	if resp.Options.UDP == nil || *resp.Options.UDP {
		t.Fatalf("response udp = %v, want false", resp.Options.UDP)
	}

	def := entrypoint.NewByType(entrypoint.TungoEntryPoint,
		tunnel.IDOption("tungo-udp-resp-default"),
		tunnel.PeerOption(validPeerKey),
		tunnel.NetOption("10.10.100.250/32"),
	)
	_ = def.Close()
	resp = toTunnelResponse(def)
	if resp.Options.UDP == nil || !*resp.Options.UDP {
		t.Fatalf("default response udp = %v, want true", resp.Options.UDP)
	}
}

func boolPointer(b bool) *bool { return &b }
