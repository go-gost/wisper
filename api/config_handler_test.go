package api

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/go-gost/wisper/config"
	"github.com/go-gost/wisper/tunnel"
	"github.com/go-gost/wisper/tunnel/entrypoint"
)

// runningConfigEntryPoint registers a live consumer of the shared p2p host. A
// settings change rebuilds that host by restarting running consumers, so the
// replacement of this object is the observable proof of the rebuild gate.
func runningConfigEntryPoint(t *testing.T) entrypoint.EntryPoint {
	t.Helper()
	ep := entrypoint.NewTCPEntryPoint(
		tunnel.IDOption("11111111-2222-3333-4444-555555555555"),
		tunnel.NameOption("probe"),
		tunnel.EndpointOption("127.0.0.1:0"),
	)
	entrypoint.Add(ep)
	t.Cleanup(func() { entrypoint.Delete(ep.ID()) })
	if err := ep.Run(); err != nil {
		t.Fatalf("run probe entrypoint: %v", err)
	}
	if ep.IsClosed() {
		t.Fatal("probe entrypoint did not start")
	}
	return ep
}

func responsePunch(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	p2p, ok := body["p2p"].(map[string]any)
	if !ok || p2p == nil {
		t.Fatalf("config has no p2p block: %v", body)
	}
	punch, ok := p2p["punch"].(map[string]any)
	if !ok || punch == nil {
		t.Fatalf("config has no p2p.punch block: %v", body)
	}
	return punch
}

// TestConfigP2PPunchRoundTrip pins both legs of the settings API: a punch block
// written by PUT is returned by GET and stored for the host builder, and a
// punch-only change restarts the running consumer that owns the host.
func TestConfigP2PPunchRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := setupTestServer(t)
	defer srv.Close()
	useGostLogger(t)

	config.Set(&config.Config{Settings: &config.Settings{P2P: &config.P2PSettings{
		Derp: "wss://relay.example/derp",
	}}})
	_, initial := getJSON(t, srv.URL+"/api/config")
	if initialP2P, ok := initial["p2p"].(map[string]any); !ok || initialP2P == nil {
		t.Fatalf("GET returned no p2p block: %v", initial)
	} else if _, ok := initialP2P["punch"]; ok {
		t.Fatalf("unconfigured GET returned a punch block: %v", initial)
	}

	old := runningConfigEntryPoint(t)

	// JSON numbers decode as float64; the PUT body carries them as ints, so
	// the expected GET values are written in the decoded form.
	punch := map[string]any{
		"mode":          "spray",
		"after_rounds":  float64(3),
		"spray_ports":   float64(512),
		"spray_every":   "2s",
		"sockets":       float64(150),
		"socket_window": "20s",
		"seed_grace":    "500ms",
	}
	req := map[string]any{"p2p": map[string]any{
		"derp":  "wss://relay.example/derp",
		"punch": punch,
	}}
	resp, body := putJSON(t, srv.URL+"/api/config", req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT punch = %d: %v, want 200", resp.StatusCode, body)
	}
	if got := entrypoint.Get(old.ID()); got == nil || got == old {
		t.Fatalf("punch change did not rebuild the running host consumer: %v", got)
	}
	t.Cleanup(func() { entrypoint.Delete(old.ID()) })

	gotPunch := responsePunch(t, body)
	for field, want := range punch {
		if got := gotPunch[field]; got != want {
			t.Errorf("punch[%q] = %v, want %v", field, got, want)
		}
	}
	_, after := getJSON(t, srv.URL+"/api/config")
	for field, want := range punch {
		if got := responsePunch(t, after)[field]; got != want {
			t.Errorf("GET punch[%q] = %v, want %v", field, got, want)
		}
	}

	want := &config.PunchSettings{
		Mode: "spray", AfterRounds: 3, SprayPorts: 512, SprayEvery: "2s",
		Sockets: 150, SocketWindow: "20s", SeedGrace: "500ms",
	}
	if saved := config.Get().Settings.P2P.Punch; !reflect.DeepEqual(saved, want) {
		t.Errorf("saved punch = %+v, want %+v", saved, want)
	}

	// Saving the same values is not a settings change: it must not tear down
	// the host a second time.
	current := entrypoint.Get(old.ID())
	resp, body = putJSON(t, srv.URL+"/api/config", req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("repeat PUT punch = %d: %v, want 200", resp.StatusCode, body)
	}
	if got := entrypoint.Get(old.ID()); got != current {
		t.Errorf("unchanged punch rebuilt the host: %v -> %v", current, got)
	}
}

// TestConfigP2PPunchInvalid: a bad punch is refused before the config is
// replaced or the host is rebuilt. The saved pointer must survive the rejected
// request unchanged: PUT works on a shallow copy of the previous settings.
func TestConfigP2PPunchInvalid(t *testing.T) {
	for _, tc := range []struct {
		name  string
		punch map[string]any
	}{
		{name: "unknown mode", punch: map[string]any{
			"mode": "sprayx", "after_rounds": 99, "spray_every": "2s",
		}},
		{name: "spray too fast", punch: map[string]any{
			"mode": "spray", "after_rounds": 99, "spray_every": "500ms",
		}},
		{name: "seed grace above one minute", punch: map[string]any{
			"mode": "spray", "spray_every": "2s", "seed_grace": "61s",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			srv := setupTestServer(t)
			defer srv.Close()
			useGostLogger(t)

			saved := &config.PunchSettings{
				Mode: "spray", AfterRounds: 3, SprayPorts: 512, SprayEvery: "2s",
				Sockets: 150, SocketWindow: "20s", SeedGrace: "500ms",
			}
			expected := *saved // independent snapshot: PUT must not mutate the saved pointer
			config.Set(&config.Config{Settings: &config.Settings{P2P: &config.P2PSettings{
				Derp: "wss://relay.example/derp", Punch: saved,
			}}})
			old := runningConfigEntryPoint(t)

			resp, body := putJSON(t, srv.URL+"/api/config", map[string]any{"p2p": map[string]any{
				"derp":  "wss://relay.example/derp",
				"punch": tc.punch,
			}})
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("PUT invalid punch = %d: %v, want 400", resp.StatusCode, body)
			}
			if msg, _ := body["error"].(string); !strings.Contains(msg, "punch.") {
				t.Errorf("error = %q, want the punch validation error", msg)
			}
			if got := config.Get().Settings.P2P.Punch; !reflect.DeepEqual(got, &expected) {
				t.Errorf("saved punch after 400 = %+v, want %+v", got, &expected)
			}
			if got := entrypoint.Get(old.ID()); got != old {
				t.Errorf("invalid punch rebuilt the host: %v", got)
			}
		})
	}
}
