package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestPunchExample loads the documented hub/phone examples through the
// production config loader and decodes the API example with the same JSON tags
// used by PUT /api/config.
func TestPunchExample(t *testing.T) {
	for _, tt := range []struct {
		name string
		file string
		want string
	}{
		{name: "hub YAML", file: "punch-hub.yaml", want: "spray"},
		{name: "phone YAML", file: "punch-phone.yaml", want: "sockets"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join("testdata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			withConfigDir(t, dir)
			if err := os.WriteFile(filepath.Join(dir, configFile), b, 0o644); err != nil {
				t.Fatal(err)
			}

			var c Config
			recovered, err := c.load()
			if err != nil || recovered {
				t.Fatalf("load example: recovered=%v err=%v", recovered, err)
			}
			if c.Settings == nil || c.Settings.P2P == nil || c.Settings.P2P.Punch == nil {
				t.Fatalf("punch block was not parsed: %+v", c.Settings)
			}
			if got := c.Settings.P2P.Punch.Mode; got != tt.want {
				t.Errorf("punch mode = %q, want %q", got, tt.want)
			}
			punch, err := c.Settings.P2P.Punch.P2PConfig()
			if err != nil {
				t.Fatalf("P2PConfig: %v", err)
			}
			if punch == nil || punch.Mode != tt.want {
				t.Errorf("p2p punch config = %+v, want mode %q", punch, tt.want)
			}
		})
	}

	t.Run("phone API JSON", func(t *testing.T) {
		b, err := os.ReadFile(filepath.Join("testdata", "punch-phone.json"))
		if err != nil {
			t.Fatal(err)
		}
		var settings Settings
		if err := json.Unmarshal(b, &settings); err != nil {
			t.Fatalf("unmarshal API example: %v", err)
		}
		if settings.P2P == nil || settings.P2P.Punch == nil {
			t.Fatalf("punch block was not parsed: %+v", settings.P2P)
		}
		if got := settings.P2P.Punch.Mode; got != "sockets" {
			t.Errorf("punch mode = %q, want sockets", got)
		}
		punch, err := settings.P2P.Punch.P2PConfig()
		if err != nil {
			t.Fatalf("P2PConfig: %v", err)
		}
		if punch == nil || punch.Mode != "sockets" {
			t.Errorf("p2p punch config = %+v, want mode sockets", punch)
		}
	})
}
