package tunnel

import (
	"fmt"
	"net"
	"strings"

	"github.com/go-gost/wisper/config"
)

// Upstream transports are gost dialer names: they select how the connection to
// a direct upstream is carried, not what is spoken on it (that is always the
// relay protocol).
const (
	UpstreamTransportTCP = "tcp"
	UpstreamTransportTLS = "tls"
	UpstreamTransportWS  = "ws"
	UpstreamTransportWSS = "wss"

	// DefaultUpstreamTransport is what an entrypoint dials when the
	// configuration leaves the transport unset.
	DefaultUpstreamTransport = UpstreamTransportTCP
	// DefaultUpstreamWSPath is the ws/wss request path gost's ws listener
	// serves by default.
	DefaultUpstreamWSPath = "/ws"
)

// UpstreamOptions is a tungo entrypoint's direct upstream: the gost relay
// server its flows are dialled through when no p2p peer is configured. With a
// peer, the upstream block must be empty — that path is fixed to relay + tcp
// over the p2p tunnel, which is already end-to-end encrypted.
type UpstreamOptions struct {
	// Addr is the relay server, host:port.
	Addr string
	// Transport is one of the UpstreamTransport constants; empty is tcp.
	Transport string
	// ServerName is the TLS server name (SNI) and the ws Host header. Empty
	// lets the node parser derive it from Addr.
	ServerName string
	// Insecure skips certificate verification. False (the default) verifies —
	// the opposite of gost's TLSConfig default, which is fail-open.
	Insecure bool
	// Path is the ws/wss request path; empty is /ws for those transports.
	Path string
	// Username and Password authenticate to the relay server (the relay
	// protocol's user-auth feature).
	Username string
	Password string
}

// Normalize fills in the defaults the rest of the system relies on. Every
// caller that stores or assembles an UpstreamOptions runs it first.
func (o *UpstreamOptions) Normalize() {
	if o == nil {
		return
	}
	o.Addr = strings.TrimSpace(o.Addr)
	o.ServerName = strings.TrimSpace(o.ServerName)
	o.Username = strings.TrimSpace(o.Username)
	if o.Transport == "" {
		o.Transport = DefaultUpstreamTransport
	}
	switch o.Transport {
	case UpstreamTransportWS, UpstreamTransportWSS:
		if o.Path == "" {
			o.Path = DefaultUpstreamWSPath
		}
	}
}

// IsZero reports whether the block carries no configuration at all: the shape a
// p2p entrypoint must have. Transport counts as unset when it is empty or the
// default.
func (o UpstreamOptions) IsZero() bool {
	return o.Addr == "" &&
		o.ServerName == "" &&
		o.Path == "" &&
		o.Username == "" &&
		o.Password == "" &&
		!o.Insecure &&
		(o.Transport == "" || o.Transport == UpstreamTransportTCP)
}

// Validate rejects an upstream the runtime cannot honor. It has a value
// receiver on purpose: it never mutates the caller's value, so Normalize is the
// caller's explicit step before storing or assembling.
func (o UpstreamOptions) Validate(hasPeer bool) error {
	if hasPeer {
		// A peer's address is the tunnel endpoint, so there is no host:port to
		// give a TLS name to, and the tunnel already encrypts the stream: the
		// one shape that works (and the one every existing config carries) is
		// relay over plain tcp.
		if !o.IsZero() {
			return fmt.Errorf("upstream is fixed to relay+tcp over p2p: leave upstream empty")
		}
		return nil
	}

	if o.Addr == "" {
		return fmt.Errorf("upstream.addr is required without a peer")
	}
	if _, _, err := net.SplitHostPort(o.Addr); err != nil {
		return fmt.Errorf("upstream.addr must be host:port")
	}
	switch o.Transport {
	case "", UpstreamTransportTCP, UpstreamTransportTLS, UpstreamTransportWS, UpstreamTransportWSS:
	default:
		return fmt.Errorf("upstream.transport %q is not one of tcp|tls|ws|wss", o.Transport)
	}
	if o.Path != "" && !strings.HasPrefix(o.Path, "/") {
		return fmt.Errorf("upstream.path must start with /")
	}
	return nil
}

// UpstreamFromConfig converts the persisted block into the runtime one. Nil
// stays nil: an absent block is an entrypoint with no direct exit, not an empty
// one.
func UpstreamFromConfig(u *config.Upstream) *UpstreamOptions {
	if u == nil {
		return nil
	}
	return &UpstreamOptions{
		Addr:       u.Addr,
		Transport:  u.Transport,
		ServerName: u.ServerName,
		Insecure:   u.Insecure,
		Path:       u.Path,
		Username:   u.Username,
		Password:   u.Password,
	}
}

// ToConfig converts the runtime block into the persisted one. Nil stays nil.
func (o *UpstreamOptions) ToConfig() *config.Upstream {
	if o == nil {
		return nil
	}
	return &config.Upstream{
		Addr:       o.Addr,
		Transport:  o.Transport,
		ServerName: o.ServerName,
		Insecure:   o.Insecure,
		Path:       o.Path,
		Username:   o.Username,
		Password:   o.Password,
	}
}
