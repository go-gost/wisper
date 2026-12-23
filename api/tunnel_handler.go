package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-gost/p2p"
	"github.com/go-gost/wisper/config"
	"github.com/go-gost/wisper/event"
	"github.com/go-gost/wisper/tunnel"
	"github.com/go-gost/wisper/tunnel/entrypoint"
)

// tunnelResponse is the JSON representation of a tunnel returned by the API.
type tunnelResponse struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Type       string            `json:"type"`
	Endpoint   string            `json:"endpoint"`
	Entrypoint string            `json:"entrypoint"`
	Status     string            `json:"status"`
	Favorite   bool              `json:"favorite"`
	CreatedAt  string            `json:"created_at"`
	Error      string            `json:"error,omitempty"`
	Options    tunnelOptionsResp `json:"options"`
	Stats      statsResponse     `json:"stats"`
	// PeerStats is every allowlisted peer's traffic, allowlist order: a p2p
	// tunnel's peers or a tun hub's spokes.
	PeerStats []peerStatsJSON `json:"peer_stats,omitempty"`
	// PeerTransport is where a p2p entrypoint's peer traffic goes right now:
	// "direct" or "derp". Empty when it is not connected, or not a p2p object.
	PeerTransport string `json:"peer_transport,omitempty"`
	// The remote peer's measured round-trip time, in milliseconds, for a p2p
	// object's peer: PeerRTTMs is the value the active transport measured (KCP
	// SRTT or QUIC RTT), PeerRtoMs the retransmit timeout the pair's KCP has
	// settled on and PeerRttVarMs the variance around it. The RTO and variance
	// are KCP-only; QUIC leaves them absent. Absent until the transport has
	// actually measured a round trip — a zero would read as "instant", where an
	// absent field says "not measured". PeerRTTLive says whether the transport
	// session exists; PeerKcpLive is the KCP-only half, kept for clients that
	// predate QUIC. The same numbers a peer_stats row carries, on the face that
	// has one peer rather than a list of them.
	PeerRTTMs    int64 `json:"peer_rtt_ms,omitempty"`
	PeerRTTLive  bool  `json:"peer_rtt_live,omitempty"`
	PeerRtoMs    int64 `json:"peer_rto_ms,omitempty"`
	PeerRttVarMs int64 `json:"peer_rttvar_ms,omitempty"`
	PeerKcpLive  bool  `json:"peer_kcp_live,omitempty"`
	// ShareEffective is the LAN-sharing backend the hub actually settled on
	// ("kernel", "userspace", or "" when sharing is disabled). ShareDowngraded
	// is true when auto fell back to userspace — the badge that explains why
	// ping does not reach the LAN.
	ShareEffective  string `json:"share_effective,omitempty"`
	ShareDowngraded bool   `json:"share_downgraded,omitempty"`
	// Lan is a tun hub's installed LAN routes and each spoke's claim of them.
	// Absent for every other type, which is what keeps a p2p tunnel's response
	// free of a section nothing fills.
	Lan *lanResponse `json:"lan,omitempty"`
	// LANRoutes is a spoke's exit: the LANs its hub has approved and the router
	// is carrying, which is not the share_lan it was configured with but what
	// became of it. Only a tun entrypoint carries any — a hub routes rather
	// than following, and every other type has no such table.
	LANRoutes []string `json:"lan_routes,omitempty"`
	// Events is this object's recent history, newest first.
	Events []eventResponse `json:"events"`
}

// peerStatsJSON is one peer's traffic in the tunnel's current run, plus the
// p2p host's live diagnostic for it (path, punch state, last error, dialled
// endpoint, ages) so the peers page can expand a row without a second call.
type peerStatsJSON struct {
	Key           string   `json:"key"`
	Alias         string   `json:"alias,omitempty"`
	Transport     string   `json:"transport,omitempty"`
	Reason        string   `json:"reason,omitempty"`
	State         string   `json:"state,omitempty"`
	Failed        bool     `json:"failed,omitempty"`
	LastError     string   `json:"last_error,omitempty"`
	PeerAddr      string   `json:"peer_addr,omitempty"`
	Candidates    int      `json:"candidates,omitempty"`
	Caps          []string `json:"caps,omitempty"`
	SessionAgeMs  int64    `json:"session_age_ms,omitempty"`
	LastRecvAgeMs int64    `json:"last_recv_age_ms,omitempty"`
	// The peer's measured round-trip time in milliseconds, whichever data plane
	// carries it: KCP's session SRTT or QUIC's connection RTT. RTTLive is the
	// display gate — absent until a live transport has actually measured a
	// round trip, because a zero would read as "instant". RTTMs is the generic
	// number the UI shows; the KCP-only trio below stays for KCP peers (and for
	// an older client that still reads those fields).
	RTTMs   int64 `json:"rtt_ms,omitempty"`
	RTTLive bool  `json:"rtt_live,omitempty"`
	// The peer's KCP round-trip measurements, in milliseconds: SrttMs the
	// smoothed RTT, RtoMs the retransmit timeout the pair's KCP has settled on,
	// RttVarMs the variance around the smoothed value. Each is absent while it
	// is zero, because an absent value says "never measured" where a zero would
	// say "measured and instant" — the display gate: only a peer whose KCP
	// session is live and has actually measured a round trip carries one.
	// KcpLive reports whether that session exists at all.
	SrttMs   int64 `json:"srtt_ms,omitempty"`
	RtoMs    int64 `json:"rto_ms,omitempty"`
	RttVarMs int64 `json:"rttvar_ms,omitempty"`
	KcpLive  bool  `json:"kcp_live,omitempty"`
	// Trace is the peer's recent punch history: short lines, oldest first
	// (newest kept), capped by the p2p host's ring.
	Trace []string `json:"trace,omitempty"`
	// TraceTimes is when each Trace line happened, as Unix milliseconds, same
	// order and length, so the UI can stamp each step without threading a
	// clock through the line text.
	TraceTimes []int64 `json:"trace_times,omitempty"`
	// LAN is the LAN routing this peer holds, as a hub's routes name it: what
	// the peer claimed over the control channel and the hub approved. It rides
	// on peer_stats rather than on the allowlist row, because the allowlist is
	// the static configuration face and this is the live table — a hub that
	// refused a claim leaves the row's own lan alone and this empty.
	LAN             []string `json:"lan,omitempty"`
	CurrentConns    uint64   `json:"current_conns"`
	TotalConns      uint64   `json:"total_conns"`
	InputBytes      uint64   `json:"input_bytes"`
	OutputBytes     uint64   `json:"output_bytes"`
	InputRateBytes  uint64   `json:"input_rate_bytes"`
	OutputRateBytes uint64   `json:"output_rate_bytes"`
}

// peerJSON is one allowlist entry: the key is the credential, the alias its
// display name. The alias is optional on the way in (it is generated when
// omitted) and always present on the way out.
type peerJSON struct {
	Key   string `json:"key"`
	Alias string `json:"alias,omitempty"`
	// LAN lists the CIDRs this spoke's hub routes for it: what the spoke
	// claimed over the control channel and the hub approved. A p2p tunnel
	// carries none — it has no hub to claim to — and a spoke claiming nothing
	// has an empty column rather than an absent one, because "holds no LAN"
	// is a state worth showing next to one that holds two.
	LAN []string `json:"lan,omitempty"`
	// Disabled keeps the peer on the list without giving it a route: its new
	// streams are closed while established ones drain.
	Disabled bool `json:"disabled,omitempty"`
	// IP is the address this peer may claim on the hub's device network: a
	// comma-separated list of host addresses, never a prefix. A p2p tunnel ignores
	// it — it has no device network.
	//
	// A pointer, because absent and empty are different requests and must not
	// arrive as one value: nil means the request said nothing about this spoke's
	// address, so the spoke keeps the one it has, and a pointer to "" means the
	// operator cleared it, so the hub allocates afresh. As a plain string the two
	// were the same value, and "says nothing" then reallocated every row of every
	// save that did not restate the addresses — addresses moving under a save that
	// never mentioned them. The field is left out of the response for a spoke with
	// no address, which is that same sentence said back: nothing to change.
	IP *string `json:"ip,omitempty"`
}

type tunnelOptionsResp struct {
	Prefix   string `json:"prefix,omitempty"`
	Hostname string `json:"hostname,omitempty"`
	Username string `json:"username,omitempty"`
	// No Password: the response never echoes the secret (CWE-522). The
	// username plus BasicAuth below are the only auth signals clients get;
	// updates resubmit the secret via tunnelCreateRequest.Password.
	BasicAuth   bool   `json:"basic_auth"`
	EnableTLS   bool   `json:"enableTLS,omitempty"`
	RewriteHost bool   `json:"rewriteHost,omitempty"`
	FileUpload  bool   `json:"file_upload,omitempty"`
	Keepalive   bool   `json:"keepalive,omitempty"`
	TTL         int    `json:"ttl,omitempty"`
	RecordMode  string `json:"record_mode,omitempty"`
	// Peer is the remote peer's base64 public key (p2p entrypoints).
	Peer string `json:"peer,omitempty"`
	// Protocol is a p2p entrypoint's inner protocol: "tcp" or "udp".
	Protocol string `json:"protocol,omitempty"`
	// Peers is a p2p tunnel's or a tun hub's inbound allowlist. Empty is valid
	// for a p2p tunnel — it runs and routes nothing — but a tun hub rejects it.
	Peers []peerJSON `json:"peers,omitempty"`
	// PeerIPs is a tun hub's address assignment whole, as the config file carries
	// it: peer key → the addresses that spoke may claim. It is the same values
	// Peers holds one row at a time, so a client may read either; a p2p tunnel
	// has no device and carries none.
	PeerIPs map[string]string `json:"peer_ips,omitempty"`
	// A tun entrypoint's device: its address, MTU, name, routed subnets and
	// DNS servers.
	Net        string `json:"net,omitempty"`
	MTU        int    `json:"mtu,omitempty"`
	DeviceName string `json:"device_name,omitempty"`
	Routes     string `json:"routes,omitempty"`
	DNS        string `json:"dns,omitempty"`
	// ShareLAN lists the hub-side LAN subnets shared with spokes
	// (comma-separated CIDRs, empty disables). ShareMode pins the
	// implementation: auto (default), kernel, or userspace.
	ShareLAN  string `json:"share_lan,omitempty"`
	ShareMode string `json:"share_mode,omitempty"`
	// BlockedPeers is a tun spoke's local inbound block list. It is its own
	// list, not the hub's allowlist; omitted when empty.
	BlockedPeers []string `json:"blocked_peers,omitempty"`
	// Direct enables the mesh data path for a tun spoke; false is the old
	// single-hub client path.
	Direct bool `json:"direct,omitempty"`
	// Rules is a tungo entrypoint's active split list: the destinations that go
	// through the tunnel, everything else dialled directly. An empty or absent
	// list is a working split — every destination direct — so it is not an
	// error to read one back empty.
	Rules []string `json:"rules,omitempty"`
	// RuleGroups are the named split lists; ActiveRuleGroup names the one in
	// use. Both are present for tungo entrypoints, including the default group
	// created from a legacy rules list.
	RuleGroups      []ruleGroupJSON `json:"rule_groups,omitempty"`
	ActiveRuleGroup string          `json:"active_rule_group,omitempty"`
	// UDP is a tungo entrypoint's UDP sniffing switch; true when hostname rules
	// apply to UDP as well as TCP. Absent on types that do not carry it.
	UDP *bool `json:"udp,omitempty"`
	// LanAllow is the hub-side policy for the LANs a spoke may claim:
	// "key=cidr" rows, each naming the supernets that spoke may claim inside.
	// A spoke with no row claims nothing at all. LanRoutes is the hub's own
	// routes, each a "cidr [via addr] [allow=keys]" spec. Both are echoed
	// whole, so a client can round-trip the policy it read back.
	LanAllow  string   `json:"lan_allow,omitempty"`
	LanRoutes []string `json:"lan_routes,omitempty"`
	// Upstream is a tungo entrypoint's direct exit: the relay server dialled
	// when there is no peer. The password is never echoed; HasPassword is the
	// only signal that one is stored.
	Upstream *upstreamJSON `json:"upstream,omitempty"`
}

// upstreamJSON is the API shape of a stored upstream. It has no password field
// on purpose: the secret is write-only, the same rule the tunnel credentials
// follow (CWE-522).
type upstreamJSON struct {
	Addr        string `json:"addr,omitempty"`
	Transport   string `json:"transport,omitempty"`
	ServerName  string `json:"server_name,omitempty"`
	Insecure    bool   `json:"insecure,omitempty"`
	Path        string `json:"path,omitempty"`
	Username    string `json:"username,omitempty"`
	HasPassword bool   `json:"has_password,omitempty"`
}

func newUpstreamJSON(up *tunnel.UpstreamOptions) *upstreamJSON {
	if up == nil {
		return nil
	}
	return &upstreamJSON{
		Addr:        up.Addr,
		Transport:   up.Transport,
		ServerName:  up.ServerName,
		Insecure:    up.Insecure,
		Path:        up.Path,
		Username:    up.Username,
		HasPassword: up.Password != "",
	}
}

// lanRouteJSON is one LAN route a tun hub installed: the CIDR, the spoke that
// claimed it (or "static" for the hub's own config), the member that reaches
// it, and the members allowed to use it.
type lanRouteJSON struct {
	Prefix string   `json:"prefix"`
	Origin string   `json:"origin"`
	Peer   string   `json:"peer"`
	Allow  []string `json:"allow,omitempty"`
}

// lanResponse is a tun hub's LAN routing for the doctor: the installed table,
// each spoke's claim, and what the hub turned down. A hub that is not running, or
// whose handler installs no prefix routes, carries an empty list — a hub with no
// LAN routes is a hub working as it did before the feature existed.
type lanResponse struct {
	Routes []lanRouteJSON `json:"routes"`
	// Claims is the same table per claimer, so a UI can show either the whole
	// net or one spoke's row of it without asking twice.
	Claims map[string]lanClaimJSON `json:"claims"`
	// Rejected is what the hub refused, newest first: the claims a spoke was
	// never told about. A refusal is never revoked and its prefix is never in
	// the table above, which is why the two lists have to be read together.
	Rejected []lanRejectedJSON `json:"rejected,omitempty"`
}

// lanRejectedJSON is one claim the hub turned down: the CIDR, the spoke that
// asked, which of the RIB's reasons said no (the reason code a search finds),
// the sentence the operator reads, and when.
type lanRejectedJSON struct {
	Prefix string `json:"prefix"`
	Peer   string `json:"peer"`
	Reason string `json:"reason"`
	Detail string `json:"detail"`
	At     string `json:"at"`
}

// lanClaimJSON is one spoke's LAN: the CIDRs it holds and who may use them.
type lanClaimJSON struct {
	Prefixes []string `json:"prefixes"`
}

// lanJSON renders the hub's installed routes as the doctor's table, and
// indexes the allow lists per claimer for the per-spoke column beside it.
func lanJSON(lan tunnel.LanState) *lanResponse {
	resp := &lanResponse{
		Routes: make([]lanRouteJSON, 0, len(lan.Routes)),
		Claims: make(map[string]lanClaimJSON),
	}
	for _, r := range lan.Routes {
		resp.Routes = append(resp.Routes, lanRouteJSON{
			Prefix: r.Prefix,
			Origin: r.Origin,
			Peer:   r.Peer,
			Allow:  r.Allow,
		})
	}
	for peer, claims := range lan.PeerClaims() {
		resp.Claims[peer] = lanClaimJSON{Prefixes: claims}
	}
	// In the journal's order, newest first, which is the order the hub keeps
	// them in: the decision that just happened is the one being looked for.
	for _, ref := range lan.Refused {
		resp.Rejected = append(resp.Rejected, lanRejectedJSON{
			Prefix: ref.Prefix,
			Peer:   ref.Peer,
			Reason: ref.Reason,
			Detail: ref.Detail,
			At:     ref.At.UTC().Format(time.RFC3339),
		})
	}
	return resp
}

type statsResponse struct {
	CurrentConns    uint64  `json:"current_conns"`
	TotalConns      uint64  `json:"total_conns"`
	TotalErrs       uint64  `json:"total_errs"`
	RequestRate     float64 `json:"request_rate"`
	InputBytes      uint64  `json:"input_bytes"`
	OutputBytes     uint64  `json:"output_bytes"`
	InputRateBytes  uint64  `json:"input_rate_bytes"`
	OutputRateBytes uint64  `json:"output_rate_bytes"`
	// The hub's LAN routing: LANs routed for, claims refused, LANs withdrawn.
	// Only a tun hub carries values; every other type leaves them zero.
	LanRouted    uint64 `json:"lan_routed"`
	LanDenied    uint64 `json:"lan_denied"`
	LanWithdrawn uint64 `json:"lan_withdrawn"`
}

// peersJSON pairs each allowlisted key with its display alias, whether it is
// switched off, and the address it may claim. A key without an alias (a config
// older than aliases) is normalized on the way out, so the UI always has a name
// to show.
//
// peerIPs is a tun hub's assignment — the map every response builds its rows
// from, since it is the one place the answers are already kept. It is passed
// rather than read from a tunnel so this stays a pure builder, and it is looked
// up per key: a p2p tunnel's rows have no address to carry, and a spoke with none
// assigned yet comes back with the field absent, which is what makes an absent
// value "keep what you have" rather than "hold nothing".
//
// lan is the hub's LAN routing per spoke — what each spoke currently holds — and
// it is passed for the same reason: the builder stays pure, a p2p tunnel passes
// nil, and a spoke holding nothing comes back with an empty column rather than
// an absent one, because "this spoke claims no LAN" is a state worth showing.
func peersJSON(peers []string, aliases map[string]string, disabled []string, peerIPs map[string]string, lan map[string][]string) []peerJSON {
	normalized := tunnel.NormalizePeerAliases(peers, aliases)
	off := make(map[string]bool, len(disabled))
	for _, k := range disabled {
		off[k] = true
	}
	out := make([]peerJSON, 0, len(peers))
	seen := make(map[string]bool, len(peers))
	for _, k := range peers {
		if a, ok := normalized[k]; ok && !seen[k] {
			seen[k] = true
			peer := peerJSON{Key: k, Alias: a, Disabled: off[k]}
			// Only a row that holds an address carries the field, so a client that
			// saves the list back is saying "unchanged" about a spoke with none —
			// which is the same thing, since there is nothing to keep and nothing to
			// change. A pointer to "" would mean the operator had asked for a new
			// address, and no response should read that way.
			if ips := peerIPs[k]; ips != "" {
				peer.IP = &ips
			}
			if claims := lan[k]; len(claims) > 0 {
				peer.LAN = claims
			}
			out = append(out, peer)
		}
	}
	return out
}

// Transport words the API adds on top of p2p's own vocabulary. p2p reports
// only peers with a live data path; these two say why a listed peer has none,
// which p2p cannot know: it has no idea whether its own relay connection is up.
// They are API-layer words and never travel on the wire between peers.
const (
	// transportConnecting is a peer with no live path while the relay is up:
	// the pair is still being established (a first connection, or a punch whose
	// underlay has not been installed yet).
	transportConnecting = "connecting"
	// transportServerUnreachable is a peer with no live path while the relay
	// itself is down: the host cannot reach the server at all, so nothing it
	// does to the peer can work.
	transportServerUnreachable = "server-unreachable"
)

// peerTransportWord names a peer's path for the API: the host's own word when
// there is a live path, and otherwise the reason there is none. relayUp is the
// host's relay state, which is what separates "still connecting" from "cannot
// reach the server": both look identical from the peer's side — an empty word —
// and reporting the second when the first is true is what made a device read
// "unreachable" for the first tens of seconds of every run.
func peerTransportWord(transport string, relayUp bool) string {
	if transport != "" {
		return transport
	}
	if !relayUp {
		return transportServerUnreachable
	}
	return transportConnecting
}

// p2pSnapshot reads the shared p2p host's status and whether it answered, as
// one reading (see tunnel.P2PHostSnapshot). It is a variable so a test can
// supply a live host without starting one: the host needs a relay socket and a
// valid identity, and what these tests pin is the mapping from its answer to
// the API's words, not the host itself.
var p2pSnapshot = tunnel.P2PHostSnapshot

// peerRTTFields carries the pair's transport RTT out of one peer's diagnostic.
// The mapping itself lives in tunnel.PeerRTTFor, so the API faces and the tun
// spoke's peer list cannot disagree about which transport to read.
func peerRTTFields(diags map[string]p2p.PeerDiagnostic, peer string) tunnel.PeerRTT {
	return tunnel.PeerRTTFor(diags, peer)
}

// traceTimesMillis maps the p2p host's per-line punch-trace stamps to Unix
// milliseconds for the wire. Nil in, nil out, so an absent trace stays absent
// rather than an empty array.
func traceTimesMillis(times []time.Time) []int64 {
	if len(times) == 0 {
		return nil
	}
	out := make([]int64, len(times))
	for i, t := range times {
		out[i] = t.UnixMilli()
	}
	return out
}

// safeSub returns a - b, or 0 if b > a (underflow guard for baseline subtraction).
func safeSub(a, b uint64) uint64 {
	if a >= b {
		return a - b
	}
	return 0
}

func toTunnelResponse(t tunnel.Tunnel) tunnelResponse {
	opts := t.Options()
	s := t.Stats()
	bl := t.StatsBaseline()
	var udp *bool
	if t.Type() == entrypoint.TungoEntryPoint {
		on := !opts.DisableUDP
		udp = &on
	}
	status := "stopped"
	errMsg := ""
	if !t.IsClosed() {
		if tunnel.IsServiceFailed(t) {
			status = "error"
			errMsg = tunnel.ServiceErrorMessage(t)
			// Fall back to Err() if the service-level error is empty.
			if errMsg == "" {
				errMsg = errStr(t.Err())
			}
		} else {
			status = "running"
		}
	} else if t.Err() != nil {
		// Closed tunnel with a recorded failure — preserve the error for display.
		errMsg = errStr(t.Err())
	}

	resp := tunnelResponse{
		ID:         t.ID(),
		Name:       t.Name(),
		Type:       t.Type(),
		Endpoint:   t.Endpoint(),
		Entrypoint: t.Entrypoint(),
		Status:     status,
		Favorite:   t.IsFavorite(),
		CreatedAt:  opts.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		Error:      errMsg,
		Options: tunnelOptionsResp{
			Prefix:          opts.Prefix,
			Hostname:        opts.Hostname,
			Username:        opts.Username,
			BasicAuth:       opts.Username != "",
			EnableTLS:       opts.EnableTLS,
			RewriteHost:     opts.RewriteHost,
			FileUpload:      opts.FileUpload,
			Keepalive:       opts.Keepalive,
			TTL:             opts.TTL,
			RecordMode:      opts.RecordMode,
			Peer:            opts.Peer,
			Protocol:        opts.Protocol,
			Peers:           peersJSON(opts.Peers, opts.PeerAliases, opts.PeerDisabled, opts.PeerIPs, nil),
			PeerIPs:         opts.PeerIPs,
			Net:             opts.Net,
			MTU:             opts.MTU,
			DeviceName:      opts.DeviceName,
			Routes:          opts.Routes,
			DNS:             opts.DNS,
			ShareLAN:        opts.ShareLAN,
			ShareMode:       tunnel.NormalizeShareMode(opts.ShareMode),
			BlockedPeers:    opts.BlockedPeers,
			Direct:          opts.Direct,
			Rules:           opts.Rules,
			RuleGroups:      ruleGroupsToJSON(opts.RuleGroups),
			ActiveRuleGroup: opts.ActiveRuleGroup,
			UDP:             udp,
			// The policy echoed as a plain string, whatever the request's pointer
			// form was: a client saving it back mid-edit sends "" — the empty
			// value it reads — which is a clear, while the pointer form above says
			// "not mentioned" and carries the hub's rows forward. Those have to
			// be two different requests, so the echo is not a pointer.
			LanAllow:  opts.LanAllow,
			LanRoutes: opts.LanRoutes,
			Upstream:  newUpstreamJSON(opts.Upstream)},
		Stats: statsResponse{
			CurrentConns:    s.CurrentConns,
			TotalConns:      safeSub(s.TotalConns, bl.TotalConns),
			TotalErrs:       safeSub(s.TotalErrs, bl.TotalErrs),
			RequestRate:     s.RequestRate,
			InputBytes:      safeSub(s.InputBytes, bl.InputBytes),
			OutputBytes:     safeSub(s.OutputBytes, bl.OutputBytes),
			InputRateBytes:  s.InputRateBytes,
			OutputRateBytes: s.OutputRateBytes,
			LanRouted:       safeSub(s.LanRouted, bl.LanRouted),
			LanDenied:       safeSub(s.LanDenied, bl.LanDenied),
			LanWithdrawn:    safeSub(s.LanWithdrawn, bl.LanWithdrawn),
		},
	}
	// The p2p host's current state per peer, when this object has p2p peers —
	// for a p2p tunnel's allowlist, a tun hub's spokes (the same peers on the
	// same host: a hub reaches its spokes over p2p, so its allowlist is a p2p
	// allowlist), and a p2p entrypoint's single peer. One snapshot read serves
	// both the path word and the per-peer diagnostics.
	//
	// A stopped object has no session and no path, so it reports none: the
	// shared host outlives an entrypoint's Close by its teardown grace, and its
	// still-live peer session would otherwise keep a stopped endpoint wearing
	// the path its last run ended on.
	//
	// A running object whose host is not up yet (an entrypoint's Start returns
	// before its Run acquires the host, and a settings change rebuilds it) is
	// not an outage either: peerTransportWord calls an empty word with the relay
	// presumed up "connecting". relayUp therefore starts true and only a live
	// snapshot can turn it false, so only a host that says its relay is down
	// makes the server unreachable.
	var transports map[string]string
	var diagnostics map[string]p2p.PeerDiagnostic
	// reportTransport gates the word itself: only a running object with p2p
	// peers has a path to report at all. Everything else — a plain tunnel, a
	// stopped endpoint — leaves peer_transport absent rather than inventing a
	// state for a session that does not exist.
	reportTransport := hasP2PPeers(opts) && status == "running"
	relayUp := true
	if reportTransport {
		if st, ok := p2pSnapshot(); ok {
			transports = st.PeerTransports
			diagnostics = st.PeerDiagnostics
			relayUp = st.RelayConnected
		}
	}
	// The hub's LAN routing, read once and used twice: the peer rows' LAN
	// column below and the routes list at the end are two views of one RIB
	// snapshot, and a second read could disagree with the first about what is
	// in force. Only a tun hub reports it, so every other type leaves both
	// views absent.
	var lan tunnel.LanState
	var peerLAN map[string][]string
	isHub := false
	if ls, ok := t.(tunnel.LanStateReporter); ok {
		lan, isHub = ls.LANState(), true
		peerLAN = lan.PeerClaims()
	}
	if ps, ok := t.(tunnel.PeerStatsReporter); ok {
		for _, p := range ps.PeerStats() {
			d := diagnostics[p.Key]
			rtt := peerRTTFields(diagnostics, p.Key)
			transport := ""
			if reportTransport {
				transport = peerTransportWord(transports[p.Key], relayUp)
			}
			row := peerStatsJSON{
				Key:             p.Key,
				Alias:           opts.PeerAliases[p.Key],
				Transport:       transport,
				Reason:          d.Reason,
				State:           d.State,
				Failed:          d.Failed,
				LastError:       d.LastError,
				PeerAddr:        d.PeerAddr,
				Candidates:      d.Candidates,
				Caps:            d.Caps,
				SessionAgeMs:    d.SessionAge.Milliseconds(),
				LastRecvAgeMs:   d.LastRecvAge.Milliseconds(),
				RTTMs:           rtt.RTTMs,
				RTTLive:         rtt.Live,
				SrttMs:          rtt.KcpSRTT(),
				RtoMs:           rtt.RTOMs,
				RttVarMs:        rtt.RTTVarMs,
				KcpLive:         rtt.KcpLive(),
				Trace:           d.Trace,
				TraceTimes:      traceTimesMillis(d.TraceTimes),
				LAN:             peerLAN[p.Key],
				CurrentConns:    p.CurrentConns,
				TotalConns:      p.TotalConns,
				InputBytes:      p.InputBytes,
				OutputBytes:     p.OutputBytes,
				InputRateBytes:  p.InputRateBytes,
				OutputRateBytes: p.OutputRateBytes,
			}
			resp.PeerStats = append(resp.PeerStats, row)
		}
	}
	// For a single-peer entrypoint (p2p) opts.Peer names it; for a tun hub
	// there is no single peer, so fall back to the first spoke so the detail
	// page still reports a representative RTT.
	rttPeer := opts.Peer
	if rttPeer == "" && len(opts.Peers) > 0 {
		rttPeer = opts.Peers[0]
	}
	if rttPeer != "" {
		if reportTransport {
			resp.PeerTransport = peerTransportWord(transports[rttPeer], relayUp)
		}
		rtt := peerRTTFields(diagnostics, rttPeer)
		resp.PeerRTTMs = rtt.RTTMs
		resp.PeerRTTLive = rtt.Live
		resp.PeerRtoMs = rtt.RTOMs
		resp.PeerRttVarMs = rtt.RTTVarMs
		resp.PeerKcpLive = rtt.KcpLive()
	}
	// The routes table and the per-spoke column on the allowlist above are the
	// same snapshot the peer rows were filled from: a hub cannot report one
	// table to one view and another to the other.
	if isHub {
		resp.Lan = lanJSON(lan)
		for i := range resp.Options.Peers {
			if claims := peerLAN[resp.Options.Peers[i].Key]; len(claims) > 0 {
				resp.Options.Peers[i].LAN = claims
			}
		}
	}
	// A spoke's exit: the LANs its hub approved, which is not the share_lan it
	// was configured with but what became of it. Only a tun entrypoint fills
	// it, and a spoke whose hub approved nothing has none.
	if !isHub && t.Type() == entrypoint.TunEntryPoint {
		if routes := entrypoint.InstalledLANRoutes(); len(routes) > 0 {
			resp.LANRoutes = routes
		}
	}
	// The badge reads what is actually running, not what was configured:
	// only a tun hub reports sharing state, so anything else stays absent.
	if ss, ok := t.(interface {
		ShareState() (string, string, string, bool)
	}); ok {
		_, _, eff, down := ss.ShareState()
		resp.ShareEffective = eff
		resp.ShareDowngraded = down
	}
	resp.Events = toEventResponses(event.List(t.ID()))
	return resp
}

// hasP2PPeers reports whether this object has peers whose state the
// process-wide p2p host knows about, and so whether its response should carry
// the host's per-peer words — the path (direct or relay), the punch state, the
// last error.
//
// It is asked of the peers rather than of a tunnel type, because the peers are
// the question and not the type: a tun hub reaches its spokes over p2p, so its
// allowlist is a p2p allowlist and it was excluded from the host snapshot only
// because its type was not p2p. An empty allowlist is not a p2p tunnel — a p2p
// tunnel may run and route nothing — so a peer-less object of any type stays
// out, and the whole-host read is skipped for it.
func hasP2PPeers(opts tunnel.Options) bool {
	return opts.Peer != "" || len(opts.Peers) > 0
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// tunnelCreateRequest is the JSON body for creating a new tunnel.
type tunnelCreateRequest struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Endpoint string `json:"endpoint"`
	Prefix   string `json:"prefix,omitempty"`
	Hostname string `json:"hostname,omitempty"`
	Username string `json:"username,omitempty"`
	// Password is a pointer so the full-tunnel PUT can tell "says nothing,
	// keep the stored secret" (nil, field absent) from "clear it" (pointer
	// to ""). The response never echoes it (CWE-522), so the UI's edit form
	// always submits nil unless the operator typed a new secret — without
	// this, every unrelated edit would wipe auth. Same nil-vs-empty
	// sentence the spoke IP field speaks.
	Password    *string `json:"password,omitempty"`
	EnableTLS   bool    `json:"enableTLS,omitempty"`
	RewriteHost bool    `json:"rewriteHost,omitempty"`
	FileUpload  bool    `json:"file_upload,omitempty"`
	Keepalive   bool    `json:"keepalive,omitempty"`
	TTL         int     `json:"ttl,omitempty"`
	RecordMode  string  `json:"record_mode,omitempty"`
	// Peer is the remote peer's base64 public key (p2p entrypoints).
	Peer string `json:"peer,omitempty"`
	// Peers is a p2p tunnel's inbound allowlist; an entry's alias is optional
	// and generated when omitted. A tun hub's spokes arrive the same way, and an
	// entry's ip is the address that spoke may claim — the field a full-tunnel PUT
	// has to carry, or the hub it rebuilds comes back with no assignment at all.
	Peers []peerJSON `json:"peers,omitempty"`
	// Net is a tun device's address (CIDR, comma-separated for several).
	Net string `json:"net,omitempty"`
	// MTU is the tun device's MTU (absent = the implementation default).
	MTU int `json:"mtu,omitempty"`
	// DeviceName is the tun device's name (absent = kernel-chosen).
	DeviceName string `json:"device_name,omitempty"`
	// Routes are the subnets routed through the device, comma-separated
	// "cidr [gw]" pairs.
	Routes string `json:"routes,omitempty"`
	// DNS is the device's DNS servers, comma-separated.
	DNS string `json:"dns,omitempty"`
	// ShareLAN lists the hub-side LAN subnets shared with spokes
	// (comma-separated CIDRs, empty disables). ShareMode pins the
	// implementation: auto (default), kernel, or userspace.
	ShareLAN  string `json:"share_lan,omitempty"`
	ShareMode string `json:"share_mode,omitempty"`
	// LanAllow is the hub-side policy for the LANs a spoke may claim:
	// "key=cidr" rows, each naming the supernets that spoke may claim inside.
	// A spoke with no row claims nothing at all. LanRoutes is the hub's own
	// routes, each a "cidr [via addr] [allow=keys]" spec.
	//
	// LanAllow is a pointer so an absent field is told apart from an empty one:
	// this PUT replaces the whole config, and a form that fills the fields it
	// owns would otherwise empty a policy nobody touched — every spoke refused
	// with "no-allow-row" an assertion later. The tunnel's own rows are carried
	// forward instead. An explicit empty value still clears it.
	LanAllow  *string  `json:"lan_allow,omitempty"`
	LanRoutes []string `json:"lan_routes,omitempty"`
}

// settlePeerIPs applies a tun hub's address policy to the rows of a request, and
// is the one door onto it: create, the full-tunnel PUT and the peers-only PUT all
// come through here, so a proposed configuration is answered the same way whichever
// request proposed it.
//
// Three rules, in this order:
//
//   - absent means unchanged. A row whose ip is not in the request keeps what the
//     spoke already holds, so a client that saves a form without restating the
//     addresses — or adds one spoke to a list it was shown — moves nothing. This is
//     the rule that makes an address attached to a spoke rather than to the list
//     position it happens to occupy.
//   - present and empty means cleared. It is the only way to ask for a new address,
//     and the ask is honoured by the allocation below.
//   - everything left blank is then filled from the hub's own subnet, in the order
//     the rows were listed.
//
// current is the assignment in force — old.Options().PeerIPs on a save of a running
// hub, nil on a create, where a spoke has nothing to keep and so is simply new.
// netSpec is the net being *asked for*, not the one the running hub holds: a PUT
// that moves a hub to a different subnet proposes exactly that, and its rows have to
// be judged against the subnet they would live on. Asking the running hub's instead
// would bless a configuration that cannot work.
//
// A non-hub gets nil and no error: a p2p tunnel has no device network, so its rows
// carry no address and there is nothing to settle.
func settlePeerIPs(tunnelType string, rows []peerJSON, current map[string]string, netSpec string) (map[string]string, error) {
	if tunnelType != tunnel.TunTunnel {
		return nil, nil
	}
	// The order is the order the rows were listed in, which is the allowlist order
	// and so the order the peers page shows and the one allocation walks. Keys are
	// trimmed here for the same reason the peers handler trims them: a padded key
	// would otherwise get a row of its own that the allowlist does not list.
	peers := make([]string, 0, len(rows))
	resolved := make(map[string]string, len(rows))
	for _, p := range rows {
		key := strings.TrimSpace(p.Key)
		peers = append(peers, key)
		if p.IP != nil {
			resolved[key] = strings.TrimSpace(*p.IP)
			continue
		}
		// Absent: the address this spoke already has. A spoke new to the hub reads
		// as the empty string, which is not "unchanged" but "nothing yet" — and so
		// is allocated below like any other blank row.
		resolved[key] = current[key]
	}
	return tunnel.AllocatePeerIPs(peers, resolved, netSpec)
}

// derefPassword unwraps an optional request password: absent means "no
// secret supplied" and settles to "" for the option layer.
func derefPassword(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// derefPolicy unwraps an optional lan_allow or lan_routes spec: absent means
// "not mentioned" and settles to "" so the option layer can carry what the
// tunnel already held. Both are the hub's own policy, and the API replaces the
// whole config on a PUT — so a form that fills the fields it owns and leaves the
// rest out would otherwise empty a policy nobody touched, every spoke refused
// with "no-allow-row" an assertion later. A request that says so deliberately
// still clears it: an empty string is a value, not an absence.
func derefPolicy(p *string, current string) string {
	if p == nil {
		return current
	}
	return *p
}

// derefRoutes is derefPolicy for the slice: absent means "carry what the tunnel
// already had" and present means "this list". The nil/empty difference has the
// same weight here as the pointer has above — a hub's own routes are the other
// half of the policy nobody's form fills, and a PUT that mentions them means it.
func derefRoutes(p, current []string) []string {
	if p == nil {
		return current
	}
	return p
}

// tunnelPolicy is the hub's own lan_allow and lan_routes strands: the two things
// a tun hub's full PUT would otherwise silently empty because no form fills them.
// A tunnel that is not a hub, or a hub with no policy, carries empty strands and
// is left alone by both.
type tunnelPolicy struct {
	LanAllow  string
	LanRoutes []string
}

func (r *tunnelCreateRequest) toOptions(peerIPs map[string]string, current tunnelPolicy) []tunnel.Option {
	peers := make([]string, 0, len(r.Peers))
	aliases := make(map[string]string, len(r.Peers))
	var disabled []string
	for _, p := range r.Peers {
		key := strings.TrimSpace(p.Key)
		peers = append(peers, key)
		if p.Alias != "" {
			aliases[key] = p.Alias
		}
		if p.Disabled {
			disabled = append(disabled, key)
		}
	}
	aliases = tunnel.NormalizePeerAliases(peers, aliases)

	return []tunnel.Option{
		tunnel.NameOption(r.Name),
		tunnel.EndpointOption(r.Endpoint),
		tunnel.PrefixOption(r.Prefix),
		tunnel.HostnameOption(r.Hostname),
		tunnel.UsernameOption(r.Username),
		tunnel.PasswordOption(derefPassword(r.Password)),
		tunnel.EnableTLSOption(r.EnableTLS),
		tunnel.RewriteHostOption(r.RewriteHost),
		tunnel.FileUploadOption(r.FileUpload),
		tunnel.KeepaliveOption(r.Keepalive),
		tunnel.TTLOption(r.TTL),
		tunnel.RecordModeOption(r.RecordMode),
		tunnel.PeerOption(r.Peer),
		tunnel.PeersOption(peers...),
		tunnel.PeerAliasesOption(aliases),
		tunnel.PeerDisabledOption(tunnel.NormalizePeerDisabled(peers, disabled)),
		// peerIPs is the settled assignment the caller passed in — it comes from
		// settlePeerIPs rather than being re-read from the rows here, so that a hub
		// rebuilt by the full-tunnel PUT cannot be handed rows nobody validated and
		// nobody allocated. Not optional, and the reason is that PUT: it rebuilds the
		// hub from this request, so an assignment missing here is a hub restarted
		// with none, every spoke refused as unknown, and SaveConfig writing peer_ips
		// back as null — a working network turned off by an unrelated edit.
		tunnel.PeerIPsOption(tunnel.NormalizePeerIPs(peers, peerIPs)),
		tunnel.NetOption(r.Net),
		tunnel.MTUOption(r.MTU),
		tunnel.DeviceNameOption(r.DeviceName),
		tunnel.RoutesOption(r.Routes),
		tunnel.DNSOption(r.DNS),
		tunnel.ShareLANOption(r.ShareLAN),
		tunnel.ShareModeOption(r.ShareMode),
		// derefPolicy rather than derefPassword, and with the tunnel's own rows
		// as the default: an absent field means "not mentioned", which on a PUT
		// that replaces the whole config must settle to what is already there
		// rather than to nothing. A hub whose operator adds a spoke and knows
		// nothing about the policy still gets the policy the hub runs with.
		tunnel.LanAllowOption(derefPolicy(r.LanAllow, current.LanAllow)),
		tunnel.LanRoutesOption(derefRoutes(r.LanRoutes, current.LanRoutes)...),
	}
}

// validateTunnelRequest rejects a request the runtime cannot honor, before any
// object is constructed. Only the types with structural requirements appear
// here; everything else is validated by its constructor.
func validateTunnelRequest(tunnelType string, req *tunnelCreateRequest) error {
	switch tunnelType {
	case tunnel.TunTunnel:
		return validateTunTunnel(req)
	}
	return nil
}

// validateTunTunnel checks what a tun hub cannot work without: a device
// address, and no endpoint — the p2p hub binds nothing, so the same rule
// tunnel/tun.go's init applies, and for the same reason (a hub carried over
// from the socket form says why it stopped working instead of silently
// changing meaning).
//
// The allowlist is not required: it is managed on its own peers page, which
// the create form never reaches, so a hub starts with no peers and its first
// one is added there. What an empty list means — up, routing nothing — is
// recorded as an event at creation and on every save that leaves it empty,
// rather than refused here.
//
// The device fields are checked by validateTunNet and friends — the same rules
// apply to both ends of the device.
//
// Routes and DNS are refused outright. They are client-side settings: they tell
// a device whose traffic is being captured what to capture and which resolver
// to use. A hub captures nothing. Worse, a hub runs with host networking, so
// the device is built in the host's network namespace and both are applied
// there — routes through netlink.RouteReplace (which replaces the host's own
// route to that subnet rather than sitting beside it) and dns through
// `resolvectl dns`. Naming a subnet the host already routes, its own LAN,
// takes the network down. Refused rather than ignored, so a config carried
// over from the socket form says why instead of quietly doing nothing.
func validateTunTunnel(r *tunnelCreateRequest) error {
	if ep := strings.TrimSpace(r.Endpoint); ep != "" {
		return fmt.Errorf("a tun hub binds no address: clear the endpoint (%s) — the peer allowlist is the whole configuration", ep)
	}
	if rs := strings.TrimSpace(r.Routes); rs != "" {
		return fmt.Errorf("a tun hub takes no routes (%s): routes are client-side, and on a hub they replace the host's own route to that subnet — its peers share the device's subnet and need none", rs)
	}
	if dns := strings.TrimSpace(r.DNS); dns != "" {
		return fmt.Errorf("a tun hub takes no dns (%s): dns is client-side, and on a hub it would register the device as a resolver on the host", dns)
	}
	if err := validateTunNet(r.Net); err != nil {
		return err
	}
	// A malformed share_lan is refused here rather than at Run: the create
	// would otherwise answer 201 and the hub would fail to start, leaving a
	// stored tunnel that never runs.
	if _, err := tunnel.ParseShareLANNets(r.ShareLAN); err != nil {
		return fmt.Errorf("share_lan %q is not a comma-separated list of CIDRs: %v", r.ShareLAN, err)
	}
	return nil
}

// prefixRe matches a DNS label: lowercase letters, digits and hyphens,
// not starting or ending with a hyphen.
var prefixRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// normalizePrefix trims and lowercases the URL host prefix and validates it.
// An empty prefix is valid (feature off). The 8-character minimum mirrors the
// production ingress requirement.
func normalizePrefix(p string) (string, error) {
	p = strings.ToLower(strings.TrimSpace(p))
	if p == "" {
		return "", nil
	}
	if len(p) < 8 || len(p) > 63 {
		return "", fmt.Errorf("prefix must be 8-63 characters")
	}
	if !prefixRe.MatchString(p) {
		return "", fmt.Errorf("prefix may contain only lowercase letters, digits and hyphens, and must not start or end with a hyphen")
	}
	return p, nil
}

func handleListTunnels(w http.ResponseWriter, r *http.Request) {
	var result []tunnelResponse
	for i := 0; i < tunnel.Count(); i++ {
		t := tunnel.GetIndex(i)
		if t != nil {
			result = append(result, toTunnelResponse(t))
		}
	}
	if result == nil {
		result = []tunnelResponse{}
	}
	writeJSON(w, http.StatusOK, result)
}

func handleCreateTunnel(w http.ResponseWriter, r *http.Request) {
	var req tunnelCreateRequest
	if !readJSON(w, r, &req) {
		return
	}

	if req.Type == "" {
		writeError(w, http.StatusBadRequest, "type is required")
		return
	}

	if p, err := normalizePrefix(req.Prefix); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	} else {
		req.Prefix = p
	}

	if err := validateTunnelRequest(req.Type, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// A create is the same door as the two saves, so it gets the same policy: a hub
	// created with spokes that name no address is given one each, and a row that
	// cannot be honoured is refused now rather than becoming a hub that authorizes
	// nothing. Nothing is preserved (nil), because nothing exists to preserve.
	// Nothing is preserved (nil), because nothing exists to preserve.
	peerIPs, err := settlePeerIPs(req.Type, req.Peers, nil, req.Net)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	t := tunnel.NewByType(req.Type, req.toOptions(peerIPs, tunnelPolicy{})...)
	if t == nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown tunnel type: %s", req.Type))
		return
	}

	// The request's action id rides the p2p seam calls Run makes (Listen,
	// Warm), so this click can be joined with the p2p log line it produced.
	if err := tunnel.RunWithContext(r.Context(), t); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start tunnel: "+err.Error())
		return
	}

	tunnel.Add(t)
	event.Record(t.ID(), event.LevelInfo, "created")
	noteNoSpokes(t)
	if err := tunnel.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}

	writeJSON(w, http.StatusCreated, toTunnelResponse(t))
}

// noteNoSpokes records that a tun hub is up with nothing to route, for the two
// moments it becomes true: a hub created before its first peer arrives, and a
// hub whose last peer was just removed on the peers page. Both read as broken
// otherwise — a hub is running, its device is there, and a request to it is
// simply never answered — and the peers page is where the fix is, so the event
// says so.
//
// A hub is the only type this applies to: a p2p tunnel is reached by its own
// peers over a separate route, so an empty list there has always been a normal
// state with nothing to announce. warn, not error — the hub is running, and the
// user is expected to be here (that is why it is empty).
func noteNoSpokes(t tunnel.Tunnel) {
	if t.Type() != tunnel.TunTunnel || len(t.Options().Peers) > 0 {
		return
	}
	event.Record(t.ID(), event.LevelWarn, "no peers yet — this hub is up but routes nothing, so requests to it go unanswered until a peer is added on the peers page")
}

func handleGetTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	t := tunnel.Get(id)
	if t == nil {
		writeError(w, http.StatusNotFound, "tunnel not found")
		return
	}
	writeJSON(w, http.StatusOK, toTunnelResponse(t))
}

func handleUpdateTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	old := tunnel.Get(id)
	if old == nil {
		writeError(w, http.StatusNotFound, "tunnel not found")
		return
	}

	var req tunnelCreateRequest
	if !readJSON(w, r, &req) {
		return
	}

	if p, err := normalizePrefix(req.Prefix); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	} else {
		req.Prefix = p
	}

	// Use the type from request; default to old type if empty.
	tunnelType := req.Type
	if tunnelType == "" {
		tunnelType = old.Type()
	}
	// Back onto the request, so toOptions reads the type this hub is actually being
	// rebuilt as. A request that omits it is the common case on the detail page, and
	// without this a tun hub whose peers carry their addresses would be rebuilt as
	// though it were not one — dropping the assignment on the floor.
	req.Type = tunnelType

	if err := validateTunnelRequest(tunnelType, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// The same policy as the peers door, and it has to be here: this PUT rebuilds
	// the hub from the request, so without this the request's raw ip text is written
	// straight through — a row off the requested subnet survives until the new hub's
	// own filter drops it, which is data loss the reply does not mention (SaveConfig
	// then persists the loss), and a PUT carrying no ip at all turns every row into
	// "" — "may claim nothing" — locking every spoke out while the empty reply says
	// nothing is assigned yet and the service says it is healthy.
	//
	// old.Options().PeerIPs is read before the Close below, because after it the
	// options are the only place an assignment still lives and the reply would be
	// built from a tunnel that no longer exists.
	// Read before the Close below: after it the options are the only place a
	// hub's policy still lives, and the carry-forward below would then move an
	// empty string into a hub that had rows.
	policy := tunnelPolicy{
		LanAllow:  old.Options().LanAllow,
		LanRoutes: old.Options().LanRoutes,
	}
	peerIPs, err := settlePeerIPs(tunnelType, req.Peers, old.Options().PeerIPs, req.Net)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// The response never echoes the password, so a PUT that omits it means
	// "unchanged", not "cleared" — carry the stored secret forward. An
	// explicit "" still clears (see tunnelCreateRequest.Password). Read
	// before the Close below: after it the options are the only copy left.
	if req.Password == nil {
		pw := old.Options().Password
		req.Password = &pw
	}

	// A p2p tunnel cannot be replaced while it lives: the process-wide host
	// routes each peer key to exactly one tunnel, so the old one must give its
	// routes up first (everything else swaps its own socket after the
	// replacement runs). A tun hub is the same shape: its allowlist is the same
	// process-wide host's, so the old one must release its routes first.
	if old.Type() == tunnel.P2PTunnel || old.Type() == tunnel.TunTunnel {
		old.Close()
	}

	// Create replacement with same ID first (before deleting old). The settled
	// assignment goes in whole, not the rows: this is the request's answer to "what
	// may each spoke claim", already validated and allocated, so the hub that comes
	// up authorizes exactly what was agreed.
	opts := append([]tunnel.Option{
		tunnel.IDOption(id),
		tunnel.CreatedAtOption(old.Options().CreatedAt),
	}, req.toOptions(peerIPs, policy)...)

	t := tunnel.NewByType(tunnelType, opts...)
	if t == nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown tunnel type: %s", tunnelType))
		return
	}

	t.SetStats(old.Stats())
	t.SetStatsBaseline(old.StatsBaseline())
	t.Favorite(old.IsFavorite())

	if err := tunnel.RunWithContext(r.Context(), t); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to restart tunnel: "+err.Error())
		return
	}

	// Swap: only delete old after new is running successfully.
	old.Close()
	tunnel.Delete(id)

	tunnel.Add(t)
	event.Record(t.ID(), event.LevelInfo, "updated")
	noteNoSpokes(t)
	if err := tunnel.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}

	writeJSON(w, http.StatusOK, toTunnelResponse(t))
}

func handleDeleteTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	t := tunnel.Get(id)
	if t == nil {
		writeError(w, http.StatusNotFound, "tunnel not found")
		return
	}

	if t.Type() == tunnel.P2PTunnel {
		// The key file is the tunnel's identity. Removing it here (not in
		// tunnel.Delete) keeps an update/replace from rotating the pubkey.
		if err := tunnel.RemoveP2PKey(id); err != nil {
			slog.Error("remove p2p key", "id", id, "err", err)
		}
	}

	name := t.Name()
	tunnel.Delete(id)
	event.Seed(id, nil)
	event.Global(event.LevelWarn, "%s: deleted", name)
	if err := tunnel.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func handleStartTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	t := tunnel.Get(id)
	if t == nil {
		writeError(w, http.StatusNotFound, "tunnel not found")
		return
	}

	if !t.IsClosed() {
		// A tunnel that failed (Run() error or service.StateFailed) is not
		// closed, but also not running — it's stuck. Close it to allow restart.
		if t.Err() != nil || tunnel.IsServiceFailed(t) {
			t.Close()
		} else {
			writeError(w, http.StatusConflict, "tunnel already running")
			return
		}
	}

	// Recreate and start
	newT := tunnel.NewByType(t.Type(), tunnel.TunnelOptions(t.Options())...)
	if newT == nil {
		writeError(w, http.StatusInternalServerError, "unknown tunnel type")
		return
	}

	newT.SetStats(t.Stats())
	newT.SetStatsBaseline(t.StatsBaseline())
	newT.Favorite(t.IsFavorite())

	if err := tunnel.RunWithContext(r.Context(), newT); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start tunnel: "+err.Error())
		return
	}

	tunnel.Set(newT)
	event.Record(newT.ID(), event.LevelInfo, "started")
	if err := tunnel.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}

	writeJSON(w, http.StatusOK, toTunnelResponse(newT))
}

func handleStopTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	t := tunnel.Get(id)
	if t == nil {
		writeError(w, http.StatusNotFound, "tunnel not found")
		return
	}

	if t.IsClosed() {
		writeError(w, http.StatusConflict, "tunnel already stopped")
		return
	}

	t.Close()
	event.Record(id, event.LevelInfo, "stopped")
	if err := tunnel.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}

	writeJSON(w, http.StatusOK, toTunnelResponse(t))
}

func handleResetTunnelStats(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	t := tunnel.Get(id)
	if t == nil {
		writeError(w, http.StatusNotFound, "tunnel not found")
		return
	}

	kind := r.URL.Query().Get("kind")
	s := t.Stats()
	bl := t.StatsBaseline()

	switch kind {
	case "input":
		bl.InputBytes = s.InputBytes
	case "output":
		bl.OutputBytes = s.OutputBytes
	case "conns":
		bl.TotalConns = s.TotalConns
	case "errors":
		bl.TotalErrs = s.TotalErrs
	default:
		bl = config.ServiceStats{
			TotalConns:  s.TotalConns,
			InputBytes:  s.InputBytes,
			OutputBytes: s.OutputBytes,
			TotalErrs:   s.TotalErrs,
		}
	}
	t.SetStatsBaseline(bl)
	if err := tunnel.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}

	writeJSON(w, http.StatusOK, toTunnelResponse(t))
}

// tunnelPeersRequest is the JSON body for saving a p2p tunnel's or a tun hub's
// allowlist on its own — the peers page changes the list without touching the
// rest of the tunnel's config.
type tunnelPeersRequest struct {
	// Peers is the allowlist as a whole, and it is a pointer for the same
	// reason the policy fields are: three meanings need three answers. Present
	// and non-empty replaces the list, which is what the peers page does. An
	// explicit empty array is the one request that empties it — a hub saved with
	// no spokes is a hub that starts fresh. Absent is the field not mentioned:
	// the list stands, because a save carrying only the policy must not be read
	// as a request to route nothing.
	Peers *[]peerJSON `json:"peers"`
	// LanAllow is the hub's lan_allow policy as the row that carries it: a spoke
	// key and the supernets it may claim inside. A row that is present and empty
	// is a spoke that may claim nothing, and an absent key keeps whatever rows it
	// already holds — the same distinction the address rows carry, because a save
	// that restated every row would let one edit drop a policy the operator never
	// mentioned.
	//
	// Left out entirely, the policy is left alone: a p2p tunnel has none, and a
	// hub saving its allowlist should not be the way a hub's policy is cleared.
	LanAllow *map[string][]string `json:"lan_allow,omitempty"`
}

// handleUpdateTunnelPeers replaces a p2p tunnel's or a tun hub's inbound
// allowlist. The list is taken in place, not by a rebuild: the process-wide
// host routes each peer key to exactly one tunnel, so the tunnel holding the
// old routes is the one that reconciles them — its service, its peer route and
// (for a hub) its tun device all keep running.
//
// Only the two p2p types answer this; anything else has no allowlist to manage.
//
// On a tun hub the same request carries the address assignment: the hub is the
// allocator of record, so a row is checked and filled here, while the request
// that carried it can still be refused with a reason, rather than left to the
// hub's own filter to drop it later as an event with nobody to answer.
func handleUpdateTunnelPeers(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	old := tunnel.Get(id)
	if old == nil {
		writeError(w, http.StatusNotFound, "tunnel not found")
		return
	}
	if old.Type() != tunnel.P2PTunnel && old.Type() != tunnel.TunTunnel {
		writeError(w, http.StatusBadRequest, "only a p2p tunnel or a tun hub manages its allowlist on its own")
		return
	}

	var req tunnelPeersRequest
	if !readJSON(w, r, &req) {
		return
	}

	// The allowlist is the one field this door may leave alone, and the shape
	// that needs it is the ordinary one: a save carrying only the policy — a
	// script, a curl, a form that never mentions the list. Reading an absent
	// array as an empty one reconciles every spoke's route away, and the streams
	// then arrive for an unregistered peer while the hub's own save answered 200.
	// That is what the live hub did, so the list is parsed only when the request
	// named it, and an absent one falls through to the policy below with the
	// routes exactly as they stood.
	if req.Peers == nil {
		applyLanAllow(w, r, old, req)
		return
	}

	peers := make([]string, 0, len(*req.Peers))
	aliases := make(map[string]string, len(*req.Peers))
	var disabled []string
	seen := make(map[string]bool, len(*req.Peers))
	for _, p := range *req.Peers {
		key := strings.TrimSpace(p.Key)
		if !tunnel.ValidPeerKey(key) {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("peer %q is not a base64 public key", key))
			return
		}
		if seen[key] {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("peer %s is listed twice", key))
			return
		}
		seen[key] = true
		peers = append(peers, key)
		if a := strings.TrimSpace(p.Alias); a != "" {
			aliases[key] = a
		}
		if p.Disabled {
			disabled = append(disabled, key)
		}
	}

	// The same policy the other two doors apply (settlePeerIPs), settled before
	// anything is applied so a row naming an address outside the hub's subnets, the
	// hub's own address, or an address another row names too is refused here with
	// the spoke and the subnet named. SetPeerIPs cannot refuse it: the hub filters
	// what it is given, and a row it drops is a spoke refused at registration with a
	// message pointing nowhere near the cause.
	//
	// old.Options().PeerIPs is what "unchanged" means here: a row that says nothing
	// about its address keeps the one its spoke already holds. And
	// old.Options().Net is what the rows are judged against, because this request
	// cannot change a hub's net, so the one in force is the one being asked about.
	//
	// The error is checked before the map is used, and that order is the whole point:
	// assignPeerIPs hands back the rows it managed alongside its error, and taking
	// the map first would answer a refused save with a partial assignment — the
	// request said no and the response saved half of it.
	ip, err := settlePeerIPs(old.Type(), *req.Peers, old.Options().PeerIPs, old.Options().Net)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// The list is taken in place: the routes are reconciled on the
	// process-wide host, so the tunnel's service keeps running and a live peer
	// stream is not cut. A conflict (a key another tunnel holds) leaves
	// everything as it was and is reported as such.
	setter, ok := old.(tunnel.PeerSetter)
	if !ok {
		writeError(w, http.StatusInternalServerError, "tunnel does not take a peer list")
		return
	}
	// Order is load-bearing. SetPeers reconciles the p2p routes and can fail; on
	// failure it has changed nothing, so the assignment is still the old one and
	// the pair stays consistent. SetPeerIPs only swaps a pointer and cannot fail.
	// Running them the other way round would leave a spoke holding a route whose
	// assignment had just been withdrawn — a black hole with nothing to show for it.
	if err := setter.SetPeers(r.Context(), peers, aliases, disabled); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if s, ok := old.(tunnel.PeerIPSetter); ok {
		if err := s.SetPeerIPs(r.Context(), ip); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	applyLanAllow(w, r, old, req)

	// Removing the last spoke is the moment an existing, working hub stops
	// answering, so the state is recorded where the user just was.
	noteNoSpokes(old)

	writeJSON(w, http.StatusOK, toTunnelResponse(old))
}

// applyLanAllow saves the policy rows a peers request carries, and persists
// whatever that request changed. Both steps live here because they are the tail
// of two paths through the door: the one that names its allowlist and the one
// that carries only the policy.
//
// The save is refused with a reason rather than a log line, and nothing is
// persisted when it is: a hub that is not running has no control channel for a
// spoke to re-assert on, so the rows would authorize nothing and the operator
// would be told the save of nothing succeeded.
func applyLanAllow(w http.ResponseWriter, r *http.Request, old tunnel.Tunnel, req tunnelPeersRequest) {
	if s, ok := old.(tunnel.LanAllowSetter); ok {
		if req.LanAllow != nil {
			if err := s.SetLanAllow(r.Context(), *req.LanAllow); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
		}
	}
	if err := tunnel.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}
}
