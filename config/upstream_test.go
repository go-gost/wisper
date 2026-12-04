package config

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestUpstreamConfigYAMLRoundTrip: the block is part of the persisted
// entrypoint, so it has to survive the file both ways, and an entrypoint without
// one must not grow an empty block.
func TestUpstreamConfigYAMLRoundTrip(t *testing.T) {
	in := &Tunnel{
		ID:   "tungo-upstream",
		Type: "tungo",
		Upstream: &Upstream{
			Addr:       "relay.example.com:443",
			Transport:  "wss",
			ServerName: "sni.example.com",
			Insecure:   true,
			Path:       "/custom",
			Username:   "bob",
			Password:   "secret",
		},
	}

	raw, err := yaml.Marshal(in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, key := range []string{"upstream:", "addr: relay.example.com:443", "transport: wss", "server_name: sni.example.com", "insecure: true", "path: /custom", "username: bob", "password: secret"} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("yaml carries no %q:\n%s", key, raw)
		}
	}

	var out Tunnel
	if err := yaml.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.Upstream == nil {
		t.Fatal("unmarshalled Upstream = nil")
	}
	if *out.Upstream != *in.Upstream {
		t.Fatalf("upstream round-trip = %+v, want %+v", *out.Upstream, *in.Upstream)
	}

	bare, err := yaml.Marshal(&Tunnel{ID: "tungo-plain", Type: "tungo"})
	if err != nil {
		t.Fatalf("marshal bare: %v", err)
	}
	if strings.Contains(string(bare), "upstream") {
		t.Errorf("an entrypoint without an upstream grew one:\n%s", bare)
	}
}
