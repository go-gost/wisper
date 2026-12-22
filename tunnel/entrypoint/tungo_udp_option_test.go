package entrypoint

import (
	"bytes"
	"os"
	"testing"

	cfg "github.com/go-gost/wisper/config"
	tp "github.com/go-gost/wisper/tunnel"
)

func TestTungoUDPOptionRoundTrip(t *testing.T) {
	// UDP sniffing is on by a new split's default.
	def := NewTungoEntryPoint(
		tp.IDOption("tungo-udp-default"),
		tp.PeerOption(testPeerKey),
		tp.NetOption("10.10.100.250/32"),
	)
	if def.Options().DisableUDP {
		t.Fatal("UDP defaulted to disabled")
	}
	_ = def.Close()

	ep := NewTungoEntryPoint(
		tp.IDOption("tungo-udp-off"),
		tp.PeerOption(testPeerKey),
		tp.NetOption("10.10.100.250/32"),
		tp.UDPOption(false),
	)
	if !ep.Options().DisableUDP {
		t.Fatal("UDPOption(false) did not reach Options()")
	}
	replacement := NewTungoEntryPoint(tp.TunnelOptions(ep.Options())...)
	if !replacement.Options().DisableUDP {
		t.Fatal("TunnelOptions lost the UDP flag")
	}
	_ = replacement.Close()

	t.Chdir(t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{})
	Add(ep)
	t.Cleanup(func() {
		Delete("tungo-udp-off")
	})

	if err := SaveConfig(); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	saved := cfg.Get().EntryPoints
	if len(saved) != 1 {
		t.Fatalf("saved %d entrypoints, want 1", len(saved))
	}
	if saved[0].UDP == nil || *saved[0].UDP {
		t.Fatalf("persisted udp = %v, want false", saved[0].UDP)
	}
	raw, err := os.ReadFile("wisper.yaml")
	if err != nil {
		t.Fatalf("read back the config: %v", err)
	}
	if !bytes.Contains(raw, []byte("udp: false")) {
		t.Fatalf("wisper.yaml carries no udp: false:\n%s", raw)
	}

	Delete("tungo-udp-off")
	LoadConfig()
	loaded := Get("tungo-udp-off")
	if loaded == nil {
		t.Fatal("LoadConfig restored no entrypoint")
	}
	if !loaded.Options().DisableUDP {
		t.Fatal("LoadConfig lost the disabled UDP flag")
	}
	Delete("tungo-udp-off")
}

func TestTungoEntryPointUDPMetadata(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{})

	for _, tc := range []struct {
		id      string
		enabled bool
	}{
		{"tungo-udp-meta-on", true},
		{"tungo-udp-meta-off", false},
	} {
		id := tc.id
		tungoCleanup(t, id)
		opts := []tp.Option{
			tp.IDOption(id),
			tp.PeerOption(testPeerKey),
			tp.NetOption("10.10.100.250/32"),
		}
		if !tc.enabled {
			opts = append(opts, tp.UDPOption(false))
		}
		ep := NewTungoEntryPoint(opts...)
		s := ep.(*tungoEntryPoint)
		if err := s.init(); err != nil {
			t.Fatalf("%s init: %v", id, err)
		}
		got := s.config.Services[0].Handler.Metadata["sniffing.udp"]
		if got != tc.enabled {
			t.Errorf("%s sniffing.udp = %v, want %v", id, got, tc.enabled)
		}
	}
}
