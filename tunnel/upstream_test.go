package tunnel

import (
	"testing"

	"github.com/go-gost/wisper/config"
)

// normalize returns a normalized copy, which is how every caller builds the
// value it validates and stores.
func normalize(u UpstreamOptions) UpstreamOptions {
	u.Normalize()
	return u
}

func TestUpstreamNormalize(t *testing.T) {
	cases := []struct {
		name string
		in   UpstreamOptions
		want UpstreamOptions
	}{
		{
			name: "empty transport defaults to tcp",
			in:   UpstreamOptions{Addr: "example.com:443"},
			want: UpstreamOptions{Addr: "example.com:443", Transport: UpstreamTransportTCP},
		},
		{
			name: "ws gets the default path",
			in:   UpstreamOptions{Addr: "example.com:443", Transport: UpstreamTransportWS},
			want: UpstreamOptions{Addr: "example.com:443", Transport: UpstreamTransportWS, Path: DefaultUpstreamWSPath},
		},
		{
			name: "wss gets the default path",
			in:   UpstreamOptions{Addr: "example.com:443", Transport: UpstreamTransportWSS},
			want: UpstreamOptions{Addr: "example.com:443", Transport: UpstreamTransportWSS, Path: DefaultUpstreamWSPath},
		},
		{
			name: "tcp keeps an explicit path",
			in:   UpstreamOptions{Addr: "example.com:443", Transport: UpstreamTransportTCP, Path: "/custom"},
			want: UpstreamOptions{Addr: "example.com:443", Transport: UpstreamTransportTCP, Path: "/custom"},
		},
		{
			name: "tls does not invent a path",
			in:   UpstreamOptions{Addr: "example.com:443", Transport: UpstreamTransportTLS},
			want: UpstreamOptions{Addr: "example.com:443", Transport: UpstreamTransportTLS},
		},
		{
			name: "address, server name and username are trimmed",
			in:   UpstreamOptions{Addr: "  example.com:443 ", ServerName: " sni.example.com ", Username: " bob "},
			want: UpstreamOptions{Addr: "example.com:443", ServerName: "sni.example.com", Username: "bob", Transport: UpstreamTransportTCP},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.in
			got.Normalize()
			if got != tc.want {
				t.Fatalf("Normalize() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestUpstreamValidate(t *testing.T) {
	cases := []struct {
		name    string
		up      UpstreamOptions
		hasPeer bool
		wantErr string
	}{
		{
			name:    "p2p with an empty block is valid",
			up:      UpstreamOptions{},
			hasPeer: true,
		},
		{
			name:    "p2p with a transport choice is refused",
			up:      UpstreamOptions{Transport: UpstreamTransportTLS},
			hasPeer: true,
			wantErr: "upstream is fixed to relay+tcp over p2p: leave upstream empty",
		},
		{
			name:    "p2p with an address is refused",
			up:      UpstreamOptions{Addr: "example.com:443"},
			hasPeer: true,
			wantErr: "upstream is fixed to relay+tcp over p2p: leave upstream empty",
		},
		{
			name:    "direct without an address",
			up:      UpstreamOptions{},
			hasPeer: false,
			wantErr: "upstream.addr is required without a peer",
		},
		{
			name:    "direct with an address that has no port",
			up:      UpstreamOptions{Addr: "example.com"},
			hasPeer: false,
			wantErr: "upstream.addr must be host:port",
		},
		{
			name:    "unknown transport",
			up:      UpstreamOptions{Addr: "example.com:443", Transport: "quic"},
			hasPeer: false,
			wantErr: `upstream.transport "quic" is not one of tcp|tls|ws|wss`,
		},
		{
			name:    "path without a leading slash",
			up:      UpstreamOptions{Addr: "example.com:443", Transport: UpstreamTransportWS, Path: "ws"},
			hasPeer: false,
			wantErr: "upstream.path must start with /",
		},
		{
			name:    "direct relay over tcp",
			up:      UpstreamOptions{Addr: "example.com:9000"},
			hasPeer: false,
		},
		{
			name:    "direct relay over wss",
			up:      UpstreamOptions{Addr: "example.com:443", Transport: UpstreamTransportWSS, ServerName: "relay.example.com", Insecure: true},
			hasPeer: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := normalize(tc.up).Validate(tc.hasPeer)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate(%t) = %v, want nil", tc.hasPeer, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Validate(%t) = nil, want %q", tc.hasPeer, tc.wantErr)
			}
			if err.Error() != tc.wantErr {
				t.Fatalf("Validate(%t) = %q, want %q", tc.hasPeer, err, tc.wantErr)
			}
		})
	}
}

func TestUpstreamIsZero(t *testing.T) {
	cases := []struct {
		name string
		up   UpstreamOptions
		want bool
	}{
		{name: "zero value", up: UpstreamOptions{}, want: true},
		{name: "explicit tcp", up: UpstreamOptions{Transport: UpstreamTransportTCP}, want: true},
		{name: "address", up: UpstreamOptions{Addr: "example.com:443"}, want: false},
		{name: "server name", up: UpstreamOptions{ServerName: "sni.example.com"}, want: false},
		{name: "username", up: UpstreamOptions{Username: "bob"}, want: false},
		{name: "password", up: UpstreamOptions{Password: "secret"}, want: false},
		{name: "path", up: UpstreamOptions{Path: "/ws"}, want: false},
		{name: "insecure", up: UpstreamOptions{Insecure: true}, want: false},
		{name: "transport", up: UpstreamOptions{Transport: UpstreamTransportTLS}, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalize(tc.up).IsZero(); got != tc.want {
				t.Fatalf("IsZero() = %t, want %t for %+v", got, tc.want, tc.up)
			}
		})
	}
}

// TestUpstreamOptionCopies: the entrypoint's options own their copy. A caller
// that reuses its struct (the API builds one per request) must not be able to
// rewrite a live entrypoint's upstream through the pointer it passed in.
func TestUpstreamOptionCopies(t *testing.T) {
	up := &UpstreamOptions{Addr: "example.com:443"}
	var opts Options
	UpstreamOption(up)(&opts)

	if opts.Upstream == nil {
		t.Fatal("UpstreamOption left Options.Upstream nil")
	}
	if opts.Upstream == up {
		t.Fatal("UpstreamOption stored the caller's pointer")
	}

	up.Addr = "changed.example.com:443"
	if got := opts.Upstream.Addr; got != "example.com:443" {
		t.Fatalf("Options.Upstream.Addr = %q after the caller mutated its struct, want the original", got)
	}

	var cleared Options
	UpstreamOption(nil)(&cleared)
	if cleared.Upstream != nil {
		t.Fatalf("UpstreamOption(nil) set Upstream = %+v, want nil", cleared.Upstream)
	}
}

// TestUpstreamConfigMapping: the file carries its own type (the config package
// cannot import this one), so the conversion is explicit and must not lose a
// field or invent a block where there was none.
func TestUpstreamConfigMapping(t *testing.T) {
	if got := UpstreamFromConfig(nil); got != nil {
		t.Fatalf("UpstreamFromConfig(nil) = %+v, want nil", got)
	}
	var nilOpts *UpstreamOptions
	if got := nilOpts.ToConfig(); got != nil {
		t.Fatalf("nil ToConfig() = %+v, want nil", got)
	}

	in := &config.Upstream{
		Addr:       "relay.example.com:443",
		Transport:  UpstreamTransportWSS,
		ServerName: "sni.example.com",
		Insecure:   true,
		Path:       "/custom",
		Username:   "bob",
		Password:   "secret",
	}

	opts := UpstreamFromConfig(in)
	if opts == nil {
		t.Fatal("UpstreamFromConfig = nil for a full block")
	}
	want := UpstreamOptions{
		Addr:       in.Addr,
		Transport:  in.Transport,
		ServerName: in.ServerName,
		Insecure:   in.Insecure,
		Path:       in.Path,
		Username:   in.Username,
		Password:   in.Password,
	}
	if *opts != want {
		t.Fatalf("UpstreamFromConfig = %+v, want %+v", *opts, want)
	}
	if back := opts.ToConfig(); back == nil || *back != *in {
		t.Fatalf("ToConfig() = %+v, want %+v", back, in)
	}
}
