package config

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-gost/p2p"
	"gopkg.in/yaml.v3"
)

func TestPunchSettingsYAMLRoundTrip(t *testing.T) {
	in := []byte(`
p2p:
  derp: wss://derp.example/derp
  punch:
    mode: spray
    afterRounds: 2
    sprayPorts: 512
    sprayEvery: 3s
    sockets: 64
    socketWindow: 15s
    seedGrace: 250ms
`)

	var settings Settings
	if err := yaml.Unmarshal(in, &settings); err != nil {
		t.Fatalf("unmarshal settings: %v", err)
	}
	if settings.P2P == nil || settings.P2P.Punch == nil {
		t.Fatal("p2p.punch block was not parsed")
	}
	want := &PunchSettings{
		Mode:         "spray",
		AfterRounds:  2,
		SprayPorts:   512,
		SprayEvery:   "3s",
		Sockets:      64,
		SocketWindow: "15s",
		SeedGrace:    "250ms",
	}
	if !reflect.DeepEqual(settings.P2P.Punch, want) {
		t.Fatalf("parsed punch = %+v, want %+v", settings.P2P.Punch, want)
	}

	out, err := yaml.Marshal(&settings)
	if err != nil {
		t.Fatalf("marshal settings: %v", err)
	}
	var got Settings
	if err := yaml.Unmarshal(out, &got); err != nil {
		t.Fatalf("re-unmarshal settings: %v", err)
	}
	if got.P2P == nil || !reflect.DeepEqual(got.P2P.Punch, want) {
		t.Fatalf("YAML round-trip lost the punch block: %+v (YAML: %s)", got.P2P, out)
	}

	without, err := yaml.Marshal(&Settings{P2P: &P2PSettings{Derp: "wss://derp.example/derp"}})
	if err != nil {
		t.Fatalf("marshal settings without punch: %v", err)
	}
	if strings.Contains(string(without), "punch:") {
		t.Fatalf("absent punch block was written: %s", without)
	}
}

func TestPunchSettingsJSONRoundTrip(t *testing.T) {
	in := []byte(`{"p2p":{"punch":{"mode":"sockets","after_rounds":2,"spray_ports":512,"spray_every":"3s","sockets":64,"socket_window":"15s","seed_grace":"250ms"}}}`)

	var settings Settings
	if err := json.Unmarshal(in, &settings); err != nil {
		t.Fatalf("unmarshal settings: %v", err)
	}
	want := &PunchSettings{
		Mode:         "sockets",
		AfterRounds:  2,
		SprayPorts:   512,
		SprayEvery:   "3s",
		Sockets:      64,
		SocketWindow: "15s",
		SeedGrace:    "250ms",
	}
	if settings.P2P == nil || !reflect.DeepEqual(settings.P2P.Punch, want) {
		t.Fatalf("parsed punch = %+v, want %+v", settings.P2P, want)
	}

	out, err := json.Marshal(&settings)
	if err != nil {
		t.Fatalf("marshal settings: %v", err)
	}
	var got Settings
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("re-unmarshal settings: %v", err)
	}
	if got.P2P == nil || !reflect.DeepEqual(got.P2P.Punch, want) {
		t.Fatalf("JSON round-trip lost the punch block: %s", out)
	}
	if bytes, err := json.Marshal(&Settings{P2P: &P2PSettings{Derp: "wss://derp.example/derp"}}); err != nil {
		t.Fatalf("marshal settings without punch: %v", err)
	} else if strings.Contains(string(bytes), "punch") {
		t.Fatalf("absent punch block was written: %s", bytes)
	}
}

func TestPunchSettingsP2PConfig(t *testing.T) {
	tests := []struct {
		name    string
		punch   *PunchSettings
		want    *p2p.PunchConfig
		wantErr bool
	}{
		{
			name:  "nil block keeps the default",
			punch: nil,
			want:  nil,
		},
		{
			name:  "zero block keeps the default",
			punch: &PunchSettings{},
			want:  nil,
		},
		{
			name:  "off keeps the default",
			punch: &PunchSettings{Mode: "off"},
			want:  nil,
		},
		{
			name: "spray with explicit durations",
			punch: &PunchSettings{
				Mode:         "spray",
				AfterRounds:  2,
				SprayPorts:   512,
				SprayEvery:   "3s",
				Sockets:      64,
				SocketWindow: "15s",
				SeedGrace:    "250ms",
			},
			want: &p2p.PunchConfig{
				Mode:         "spray",
				AfterRounds:  2,
				SprayPorts:   512,
				SprayEvery:   3 * time.Second,
				Sockets:      64,
				SocketWindow: 15 * time.Second,
				SeedGrace:    250 * time.Millisecond,
			},
		},
		{
			name: "sockets with empty durations keeps p2p defaults",
			punch: &PunchSettings{
				Mode:    "sockets",
				Sockets: 150,
			},
			want: &p2p.PunchConfig{
				Mode:    "sockets",
				Sockets: 150,
			},
		},
		{
			name:    "unparsable duration is rejected",
			punch:   &PunchSettings{Mode: "spray", SprayEvery: "soon"},
			wantErr: true,
		},
		{
			name:    "unknown mode is rejected",
			punch:   &PunchSettings{Mode: "sprayx"},
			wantErr: true,
		},
		{
			name:    "negative afterRounds is rejected",
			punch:   &PunchSettings{Mode: "spray", AfterRounds: -1},
			wantErr: true,
		},
		{
			name:    "negative sprayPorts is rejected",
			punch:   &PunchSettings{Mode: "spray", SprayPorts: -1},
			wantErr: true,
		},
		{
			name:    "negative sockets is rejected",
			punch:   &PunchSettings{Mode: "sockets", Sockets: -1},
			wantErr: true,
		},
		{
			name:    "sprayEvery below one second is rejected",
			punch:   &PunchSettings{Mode: "spray", SprayEvery: "500ms"},
			wantErr: true,
		},
		{
			name:    "socketWindow above one minute is rejected",
			punch:   &PunchSettings{Mode: "sockets", SocketWindow: "61s"},
			wantErr: true,
		},
		{
			name:    "seedGrace above one minute is rejected",
			punch:   &PunchSettings{Mode: "sockets", SeedGrace: "61s"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.punch.P2PConfig()
			if (err != nil) != tt.wantErr {
				t.Fatalf("P2PConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("P2PConfig() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPunchSettingsValidate(t *testing.T) {
	tests := []struct {
		name    string
		punch   *PunchSettings
		wantErr bool
	}{
		{name: "nil block", punch: nil},
		{name: "zero block", punch: &PunchSettings{}},
		{name: "off ignores the other fields", punch: &PunchSettings{Mode: "off", SprayEvery: "500ms", Sockets: -1}},
		{name: "empty durations keep defaults", punch: &PunchSettings{Mode: "spray"}},
		{name: "large counts are left to p2p's clamps", punch: &PunchSettings{Mode: "sockets", SprayPorts: 99999, Sockets: 99999}},
		{name: "unknown mode", punch: &PunchSettings{Mode: "sprayx"}, wantErr: true},
		{name: "negative afterRounds", punch: &PunchSettings{Mode: "spray", AfterRounds: -1}, wantErr: true},
		{name: "negative sprayPorts", punch: &PunchSettings{Mode: "spray", SprayPorts: -1}, wantErr: true},
		{name: "negative sockets", punch: &PunchSettings{Mode: "sockets", Sockets: -1}, wantErr: true},
		{name: "sprayEvery below one second", punch: &PunchSettings{Mode: "spray", SprayEvery: "500ms"}, wantErr: true},
		{name: "socketWindow above one minute", punch: &PunchSettings{Mode: "sockets", SocketWindow: "61s"}, wantErr: true},
		{name: "negative sprayEvery", punch: &PunchSettings{Mode: "spray", SprayEvery: "-1s"}, wantErr: true},
		{name: "negative socketWindow", punch: &PunchSettings{Mode: "sockets", SocketWindow: "-1s"}, wantErr: true},
		{name: "negative seedGrace", punch: &PunchSettings{Mode: "sockets", SeedGrace: "-1s"}, wantErr: true},
		{name: "seedGrace above one minute", punch: &PunchSettings{Mode: "sockets", SeedGrace: "61s"}, wantErr: true},
		{name: "unparsable sprayEvery", punch: &PunchSettings{Mode: "spray", SprayEvery: "soon"}, wantErr: true},
		{name: "unparsable socketWindow", punch: &PunchSettings{Mode: "sockets", SocketWindow: "later"}, wantErr: true},
		{name: "unparsable seedGrace", punch: &PunchSettings{Mode: "sockets", SeedGrace: "never"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.punch.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
