package api

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-gost/wisper/config"
	"github.com/go-gost/wisper/event"
	"github.com/go-gost/wisper/tunnel"
	"github.com/go-gost/wisper/tunnel/entrypoint"
)

// entrypointCreateRequest is the JSON body for creating a new entrypoint.
type entrypointCreateRequest struct {
	ID        string `json:"id,omitempty"`
	Type      string `json:"type"`
	Name      string `json:"name"`
	Endpoint  string `json:"endpoint"`
	Keepalive bool   `json:"keepalive,omitempty"`
	TTL       int    `json:"ttl,omitempty"`
	// Peer is the remote peer's base64 public key (p2p, tun and tungo
	// entrypoints).
	Peer string `json:"peer,omitempty"`
	// Protocol is a p2p entrypoint's inner protocol: "tcp" (default) or "udp".
	Protocol string `json:"protocol,omitempty"`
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
	// ShareLAN lists the LAN subnets this spoke shares with the hub,
	// comma-separated CIDRs. Empty disables sharing.
	ShareLAN string `json:"share_lan,omitempty"`
	// ShareMode pins the sharing implementation (auto/kernel/userspace).
	// Empty leaves the default (auto).
	ShareMode string `json:"share_mode,omitempty"`
	// BlockedPeers is the spoke's local inbound block list. It is a pointer
	// so an omitted field is distinguishable from an explicit clear: absent
	// on an update keeps the old list, [] clears it.
	BlockedPeers *[]string `json:"blocked_peers,omitempty"`
	// Direct enables the mesh data path. A pointer for the same reason: absent
	// on an update keeps the old value, explicit false turns it off.
	Direct *bool `json:"direct,omitempty"`
	// Rules is a tungo entrypoint's active split list: the destinations that
	// go through the tunnel, everything else dialled directly. An empty list
	// is a working split. It remains the legacy alias of the active group's
	// rules when rule_groups is present.
	Rules *[]string `json:"rules,omitempty"`
	// RuleGroups is a tungo entrypoint's full set of named split rule sets.
	// Omitted on an update keeps the saved groups; present replaces them whole.
	RuleGroups *[]ruleGroupJSON `json:"rule_groups,omitempty"`
	// ActiveRuleGroup names the group the split uses. Omitted on an update
	// keeps the old group when it still exists, else the first group.
	ActiveRuleGroup *string `json:"active_rule_group,omitempty"`
	// UDP enables UDP sniffing for a tungo entrypoint: the QUIC ClientHello SNI
	// lets hostname rules select the tunnel for UDP as they do for TCP. A pointer
	// so absent on an update keeps the saved value; a create defaults to on.
	UDP *bool `json:"udp,omitempty"`
	// Upstream is a tungo entrypoint's direct exit: the relay server dialled
	// when peer is empty. Absent on an update keeps the saved block; present
	// replaces it whole. The password is a pointer so absent can mean "keep the
	// stored secret" — the response never echoes it, so an edit form cannot
	// resend it.
	Upstream *upstreamRequest `json:"upstream,omitempty"`
}

// upstreamRequest is the API shape of a tungo entrypoint's direct upstream.
type upstreamRequest struct {
	Addr       string  `json:"addr,omitempty"`
	Transport  string  `json:"transport,omitempty"`
	ServerName string  `json:"server_name,omitempty"`
	Insecure   bool    `json:"insecure,omitempty"`
	Path       string  `json:"path,omitempty"`
	Username   string  `json:"username,omitempty"`
	Password   *string `json:"password,omitempty"`
}

// ruleGroupJSON is one named split-rule set on the wire. Rules is always an
// array, empty for a group that sends every destination direct.
type ruleGroupJSON struct {
	Name  string   `json:"name"`
	Rules []string `json:"rules"`
}

func ruleGroupsFromJSON(groups []ruleGroupJSON) []tunnel.RuleGroup {
	if groups == nil {
		return nil
	}
	out := make([]tunnel.RuleGroup, len(groups))
	for i, g := range groups {
		out[i] = tunnel.RuleGroup{Name: g.Name, Rules: append([]string(nil), g.Rules...)}
	}
	return out
}

func ruleGroupsToJSON(groups []tunnel.RuleGroup) []ruleGroupJSON {
	if len(groups) == 0 {
		return nil
	}
	out := make([]ruleGroupJSON, len(groups))
	for i, g := range groups {
		rules := append([]string{}, g.Rules...)
		out[i] = ruleGroupJSON{Name: g.Name, Rules: rules}
	}
	return out
}

// upstreamOptions converts the request block into the runtime one. Nil means
// the request carried no block: whether that is "keep the old one" or "there is
// none" was decided by resolveUpdateRequest before this point.
func (r *upstreamRequest) upstreamOptions() *tunnel.UpstreamOptions {
	if r == nil {
		return nil
	}
	up := &tunnel.UpstreamOptions{
		Addr:       r.Addr,
		Transport:  r.Transport,
		ServerName: r.ServerName,
		Insecure:   r.Insecure,
		Path:       r.Path,
		Username:   r.Username,
	}
	if r.Password != nil {
		up.Password = *r.Password
	}
	up.Normalize()
	return up
}

// resolveUpdateRequest applies what a full update request may leave out. The
// rules list is a live object the running split owns; the p2p-only fields
// describe the old mode, so a request that switches this tungo to a direct
// upstream does not inherit them (and must not be refused by them) while every
// other type keeps today's carry-forward; and the upstream block is made
// concrete here so validation and the constructor see the same values.
func resolveUpdateRequest(oldOpts tunnel.Options, req *entrypointCreateRequest) {
	if req.Type == entrypoint.TungoEntryPoint {
		resolveTungoRuleGroups(oldOpts, req)
	} else if req.Rules == nil {
		rules := append([]string(nil), oldOpts.Rules...)
		req.Rules = &rules
	}
	if req.Type == entrypoint.TungoEntryPoint && req.UDP == nil {
		udp := !oldOpts.DisableUDP
		req.UDP = &udp
	}
	directTungo := req.Type == entrypoint.TungoEntryPoint && strings.TrimSpace(req.Peer) == ""
	if !directTungo {
		if req.BlockedPeers == nil {
			blocked := append([]string(nil), oldOpts.BlockedPeers...)
			req.BlockedPeers = &blocked
		}
		if req.Direct == nil {
			direct := oldOpts.Direct
			req.Direct = &direct
		}
	}
	explicitUpstream := req.Upstream != nil
	req.Upstream = resolveUpstreamRequest(req.Upstream, oldOpts.Upstream)
	// A p2p run has no upstream at all. A block the old direct mode carried is
	// dropped here — otherwise a stored address would make the way back to p2p
	// impossible — while a block this request supplied explicitly is left in
	// place for validation to reject as a contradiction.
	if strings.TrimSpace(req.Peer) != "" && !explicitUpstream {
		req.Upstream = nil
	}
}

// resolveTungoRuleGroups carries a split's saved groups through an update
// that omits them, applies the legacy rules field to the active group, and
// keeps the active name when the saved group still exists. A request that
// names only active_rule_group keeps the saved groups and switches among them.
func resolveTungoRuleGroups(oldOpts tunnel.Options, req *entrypointCreateRequest) {
	oldGroups, oldActive, oldRules := tunnel.NormalizeRuleGroups(
		oldOpts.RuleGroups, oldOpts.ActiveRuleGroup, oldOpts.Rules,
	)
	switch {
	case req.RuleGroups == nil && req.Rules == nil && req.ActiveRuleGroup == nil:
		groups := ruleGroupsToJSON(oldGroups)
		active := oldActive
		rules := slices.Clone(oldRules)
		req.RuleGroups = &groups
		req.ActiveRuleGroup = &active
		req.Rules = &rules
	case req.RuleGroups == nil && req.Rules != nil:
		groups := tunnel.CloneRuleGroups(oldGroups)
		active := oldActive
		if req.ActiveRuleGroup != nil {
			active = strings.TrimSpace(*req.ActiveRuleGroup)
		}
		for i := range groups {
			if groups[i].Name == active {
				groups[i].Rules = slices.Clone(*req.Rules)
				break
			}
		}
		out := ruleGroupsToJSON(groups)
		req.RuleGroups = &out
		if req.ActiveRuleGroup == nil {
			req.ActiveRuleGroup = &active
		}
	case req.RuleGroups != nil:
		if req.ActiveRuleGroup == nil {
			active := strings.TrimSpace(oldActive)
			found := false
			for _, g := range *req.RuleGroups {
				if strings.TrimSpace(g.Name) == active && active != "" {
					found = true
					break
				}
			}
			if !found && len(*req.RuleGroups) > 0 {
				active = strings.TrimSpace((*req.RuleGroups)[0].Name)
			}
			if active != "" {
				req.ActiveRuleGroup = &active
			}
		}
	default: // active_rule_group only: keep the saved groups and switch.
		groups := ruleGroupsToJSON(oldGroups)
		req.RuleGroups = &groups
	}
}

// resolveUpstreamRequest fills in what a block may leave out: an absent block
// keeps the old upstream whole, and an absent password keeps the old secret
// while the username still matches — the response never echoes the password, so
// a GET→edit→PUT cycle cannot resend it. A different username starts from
// nothing rather than inheriting another account's secret.
func resolveUpstreamRequest(req *upstreamRequest, old *tunnel.UpstreamOptions) *upstreamRequest {
	if req == nil {
		if old == nil {
			return nil
		}
		return &upstreamRequest{
			Addr:       old.Addr,
			Transport:  old.Transport,
			ServerName: old.ServerName,
			Insecure:   old.Insecure,
			Path:       old.Path,
			Username:   old.Username,
			Password:   &old.Password,
		}
	}
	if req.Password == nil && old != nil && old.Username == req.Username {
		password := old.Password
		req.Password = &password
	}
	return req
}

func (r *entrypointCreateRequest) toOptions() []tunnel.Option {
	return []tunnel.Option{
		tunnel.IDOption(r.ID),
		tunnel.NameOption(r.Name),
		tunnel.EndpointOption(r.Endpoint),
		tunnel.KeepaliveOption(r.Keepalive),
		tunnel.TTLOption(r.TTL),
		tunnel.PeerOption(r.Peer),
		tunnel.ProtocolOption(r.Protocol),
		tunnel.NetOption(r.Net),
		tunnel.MTUOption(r.MTU),
		tunnel.DeviceNameOption(r.DeviceName),
		tunnel.RoutesOption(r.Routes),
		tunnel.DNSOption(r.DNS),
		tunnel.ShareLANOption(r.ShareLAN),
		tunnel.ShareModeOption(r.ShareMode),
		tunnel.BlockedPeersOption(derefStrings(r.BlockedPeers)...),
		tunnel.DirectOption(derefBool(r.Direct)),
		tunnel.RulesOption(derefStrings(r.Rules)...),
		tunnel.RuleGroupsOption(ruleGroupsFromJSON(derefRuleGroups(r.RuleGroups)), derefString(r.ActiveRuleGroup)),
		tunnel.UDPOption(derefBoolDefault(r.UDP, true)),
		tunnel.UpstreamOption(r.Upstream.upstreamOptions()),
	}
}

func derefStrings(p *[]string) []string {
	if p == nil {
		return nil
	}
	return *p
}

func derefRuleGroups(p *[]ruleGroupJSON) []ruleGroupJSON {
	if p == nil {
		return nil
	}
	return *p
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefBool(p *bool) bool {
	return p != nil && *p
}

func derefBoolDefault(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

// validateTunNet rejects a device address the tun listener would otherwise
// skip silently: x splits "net" and drops every entry it cannot parse, so a
// typo would start a device with no address at all.
func validateTunNet(netStr string) error {
	if strings.TrimSpace(netStr) == "" {
		return fmt.Errorf("net is required: the device address, e.g. 10.10.0.1/24")
	}
	for _, s := range strings.Split(netStr, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(s); err != nil {
			return fmt.Errorf("invalid net %q: %v", s, err)
		}
	}
	return nil
}

// validateTunRoutes checks the optional route list ("cidr [gw]" pairs). Like
// net, an unparseable entry is skipped by the listener, so a typo would leave a
// subnet unreachable with no error anywhere.
func validateTunRoutes(routes string) error {
	for _, s := range strings.Split(routes, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		fields := strings.Fields(s)
		if _, _, err := net.ParseCIDR(fields[0]); err != nil {
			return fmt.Errorf("invalid route %q: %v", fields[0], err)
		}
		if len(fields) > 1 && net.ParseIP(fields[1]) == nil {
			return fmt.Errorf("invalid route gateway %q", fields[1])
		}
	}
	return nil
}

// validateTunDNS checks the optional comma-separated DNS server list.
func validateTunDNS(dns string) error {
	for _, s := range strings.Split(dns, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if net.ParseIP(s) == nil {
			return fmt.Errorf("invalid dns server %q", s)
		}
	}
	return nil
}

// validateRuleGroups trims and checks the named groups, their active name and
// its consistency with a legacy rules list when both are supplied. It mutates
// names to their trimmed form, the one validation and construction both see.
func validateRuleGroups(groups []ruleGroupJSON, active *string, legacyRules *[]string) error {
	if len(groups) == 0 {
		return fmt.Errorf("rule_groups must contain at least one group")
	}
	seen := make(map[string]bool, len(groups))
	for i := range groups {
		groups[i].Name = strings.TrimSpace(groups[i].Name)
		if groups[i].Name == "" {
			return fmt.Errorf("rule_groups[%d].name is required", i)
		}
		if seen[groups[i].Name] {
			return fmt.Errorf("duplicate rule group name %q", groups[i].Name)
		}
		seen[groups[i].Name] = true
	}
	activeName := groups[0].Name
	if active != nil {
		activeName = strings.TrimSpace(*active)
		if activeName == "" {
			return fmt.Errorf("active_rule_group is required")
		}
		if !seen[activeName] {
			return fmt.Errorf("active_rule_group %q is not in rule_groups", activeName)
		}
		*active = activeName
	}
	if legacyRules != nil {
		var activeRules []string
		for _, g := range groups {
			if g.Name == activeName {
				activeRules = g.Rules
				break
			}
		}
		if !slices.Equal(activeRules, *legacyRules) {
			return fmt.Errorf("rules and rule_groups disagree")
		}
	}
	return nil
}

// validateEntryPointRequest rejects a request the runtime cannot honor, before
// any object is constructed.
func validateEntryPointRequest(epType string, req *entrypointCreateRequest) error {
	// The rule list belongs to the split: a tun or p2p entrypoint has no split to
	// apply it to, so a request that carries one is a client bug worth naming
	// rather than a field that is silently dropped.
	if epType != entrypoint.TungoEntryPoint && len(derefStrings(req.Rules)) > 0 {
		return fmt.Errorf("rules applies to tungo entrypoints")
	}
	if epType != entrypoint.TungoEntryPoint && req.RuleGroups != nil {
		return fmt.Errorf("rule_groups applies to tungo entrypoints")
	}
	if epType != entrypoint.TungoEntryPoint && req.ActiveRuleGroup != nil {
		return fmt.Errorf("active_rule_group applies to tungo entrypoints")
	}
	if epType != entrypoint.TungoEntryPoint && req.UDP != nil {
		return fmt.Errorf("udp applies to tungo entrypoints")
	}
	if epType == entrypoint.TungoEntryPoint {
		if req.ActiveRuleGroup != nil && req.RuleGroups == nil {
			return fmt.Errorf("active_rule_group requires rule_groups")
		}
		if req.RuleGroups != nil {
			if err := validateRuleGroups(*req.RuleGroups, req.ActiveRuleGroup, req.Rules); err != nil {
				return err
			}
		}
	}
	switch epType {
	case entrypoint.TunEntryPoint:
		return validateTunEntryPoint(req)
	case entrypoint.TungoEntryPoint:
		return validateTungoEntryPoint(req)
	}
	return nil
}

// validateDeviceFields checks what every device entrypoint shares: the device
// address, the route list and the resolver list. The listener skips an entry it
// cannot parse without a word, so a typo here is a device that silently misses a
// subnet or answers no queries.
func validateDeviceFields(r *entrypointCreateRequest) error {
	if err := validateTunNet(r.Net); err != nil {
		return err
	}
	if err := validateTunRoutes(r.Routes); err != nil {
		return err
	}
	return validateTunDNS(r.DNS)
}

// validateTungoEntryPoint checks what a split spoke cannot do without: the
// device fields, an exit (either the hub's public key or a direct relay server,
// exactly one of them), and a split list that may be empty — that is a working
// split which sends everything direct.
func validateTungoEntryPoint(r *entrypointCreateRequest) error {
	if err := validateDeviceFields(r); err != nil {
		return err
	}
	hasPeer := strings.TrimSpace(r.Peer) != ""
	if hasPeer && r.Upstream != nil && strings.TrimSpace(r.Upstream.Addr) != "" {
		return fmt.Errorf("peer and upstream.addr are mutually exclusive")
	}
	if err := validateTungoSplit(r, hasPeer); err != nil {
		return err
	}
	var up tunnel.UpstreamOptions
	if u := r.Upstream.upstreamOptions(); u != nil {
		up = *u
	}
	if err := up.Validate(hasPeer); err != nil {
		return err
	}
	if hasPeer && !tunnel.ValidPeerKey(r.Peer) {
		return fmt.Errorf("peer must be the hub's base64 public key")
	}
	if !hasPeer {
		// These describe the p2p mode: the mesh data path and the local block
		// list are about peers, and share_lan is a tun hub's business. Silently
		// dropping them would leave a saved field nothing reads again.
		if r.Direct != nil {
			return fmt.Errorf("direct applies to p2p entrypoints")
		}
		if r.BlockedPeers != nil {
			return fmt.Errorf("blocked_peers applies to p2p entrypoints")
		}
		if strings.TrimSpace(r.ShareLAN) != "" {
			return fmt.Errorf("share_lan applies to tun entrypoints")
		}
	}
	return nil
}

// The two catch-alls a split defaults to when its route list is empty. A device
// that captures only one address family sends every flow of the other one around
// the tunnel, so the default is full capture; an operator who writes a narrower
// list (including a single family's catch-all) has chosen that trade-off.
const (
	catchAllV4 = "0.0.0.0/0"
	catchAllV6 = "::/0"
)

// tungoDefaultDNS is the resolver a split hands its device when the form leaves
// dns empty: the address the hub's dns service answers on (the design's §5.1).
// It is only handed out when the routes actually reach it: a resolver the device
// cannot route to is worse than none, because blank dns means "no override, use
// the phone's own resolver".
const tungoDefaultDNS = "192.168.100.100"

// validateTungoSplit normalises the split's device fields in place and before
// the entrypoint is built:
//
//   - an empty route list defaults to both catch-alls, capturing all traffic;
//     the split rules then decide which flows use the tunnel and which go direct.
//     Any explicit list is a deliberate choice and is left exactly as written —
//     including only one family's catch-all, which lets that other family's
//     flows bypass the split;
//   - an empty dns list is filled in with the tunnel's own resolver, but only
//     when the routes cover it: a narrow split keeps its dns empty and lets the
//     phone resolve, rather than handing the device an unreachable server. The
//     route list is never widened to make the default fit — that would send
//     traffic into the tunnel the operator deliberately kept out.
func validateTungoSplit(r *entrypointCreateRequest, hasPeer bool) error {
	if strings.TrimSpace(r.Routes) == "" {
		r.Routes = catchAllV4 + ", " + catchAllV6
	}
	// The hub's resolver only exists on the p2p path: a direct upstream has no
	// such server, and handing the device an address it cannot reach is worse
	// than leaving dns empty (which means "use the phone's own resolver").
	if hasPeer && strings.TrimSpace(r.DNS) == "" && routesReach(r.Routes, tungoDefaultDNS) {
		r.DNS = tungoDefaultDNS
	}
	return nil
}

// routesReach reports whether one of the comma-separated route entries covers
// addr. A route is a "cidr [gw]" pair; only the CIDR counts, and a prefix of one
// family never covers an address of the other, however the two compare as bytes.
func routesReach(routes, addr string) bool {
	ip := net.ParseIP(addr)
	if ip == nil {
		return false
	}
	for _, s := range strings.Split(routes, ",") {
		fields := strings.Fields(strings.TrimSpace(s))
		if len(fields) == 0 {
			continue
		}
		_, n, err := net.ParseCIDR(fields[0])
		if err != nil {
			continue
		}
		if (n.IP.To4() == nil) != (ip.To4() == nil) {
			continue
		}
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// validateTunEntryPoint checks what a tun spoke cannot do without: a device
// address and the hub's public key, plus the one device field of its own —
// share_lan, the LAN it hands its hub.
func validateTunEntryPoint(r *entrypointCreateRequest) error {
	if err := validateDeviceFields(r); err != nil {
		return err
	}
	if !tunnel.ValidPeerKey(r.Peer) {
		return fmt.Errorf("peer must be the hub's base64 public key")
	}
	// A malformed share_lan is refused here rather than at Run, as for a tun
	// hub (see validateTunTunnel): the create would otherwise answer 201 and
	// the spoke would fail to start, leaving a stored entrypoint that never
	// runs.
	if _, err := tunnel.ParseShareLANNets(r.ShareLAN); err != nil {
		return fmt.Errorf("share_lan %q is not a comma-separated list of CIDRs: %v", r.ShareLAN, err)
	}
	return nil
}

func handleListEntrypoints(w http.ResponseWriter, r *http.Request) {
	var result []tunnelResponse
	for i := 0; i < entrypoint.Count(); i++ {
		ep := entrypoint.GetIndex(i)
		if ep != nil {
			result = append(result, toTunnelResponse(ep))
		}
	}
	if result == nil {
		result = []tunnelResponse{}
	}
	writeJSON(w, http.StatusOK, result)
}

func handleCreateEntrypoint(w http.ResponseWriter, r *http.Request) {
	var req entrypointCreateRequest
	if !readJSON(w, r, &req) {
		return
	}

	if req.Type == "" {
		writeError(w, http.StatusBadRequest, "type is required")
		return
	}

	if err := validateEntryPointRequest(req.Type, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ep := entrypoint.NewByType(req.Type, req.toOptions()...)
	if ep == nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown entrypoint type: %s", req.Type))
		return
	}

	// A second tun entrypoint cannot run (one VPN device, see CheckTunDeviceFree),
	// so the create is refused before it leaves a stopped entrypoint behind.
	if err := entrypoint.CheckTunDeviceFree(ep.ID()); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	// Add before starting: an Android tun entrypoint waits for a device the
	// app's poll hands over only once the entrypoint is listed, so it has to be
	// in the list before Start goes looking for one.
	entrypoint.Add(ep)
	event.Record(ep.ID(), event.LevelInfo, "created")
	entrypoint.Start(r.Context(), ep)
	if err := entrypoint.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}

	writeJSON(w, http.StatusCreated, toTunnelResponse(ep))
}

func handleGetEntrypoint(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ep := entrypoint.Get(id)
	if ep == nil {
		writeError(w, http.StatusNotFound, "entrypoint not found")
		return
	}
	writeJSON(w, http.StatusOK, toTunnelResponse(ep))
}

const (
	defaultEntrypointRequestLimit = 50
	maxEntrypointRequestLimit     = 500
)

type entrypointRequestsResponse struct {
	Requests []entrypoint.Request `json:"requests"`
}

func handleGetEntrypointRequests(w http.ResponseWriter, r *http.Request) {
	ep := entrypoint.Get(r.PathValue("id"))
	if ep == nil {
		writeError(w, http.StatusNotFound, "entrypoint not found")
		return
	}

	limit := defaultEntrypointRequestLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		limit = n
	}
	if limit > maxEntrypointRequestLimit {
		limit = maxEntrypointRequestLimit
	}

	var requests []entrypoint.Request
	if lister, ok := ep.(interface {
		Requests(int) []entrypoint.Request
	}); ok {
		requests = lister.Requests(limit)
	}
	if requests == nil {
		requests = []entrypoint.Request{}
	}
	writeJSON(w, http.StatusOK, entrypointRequestsResponse{Requests: requests})
}

type entrypointRulesRequest struct {
	// A pointer distinguishes "no rules field" from an explicit [] — the latter
	// is a valid split that sends every flow direct.
	Rules *[]string `json:"rules"`
}

func handleUpdateEntrypointRules(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ep := entrypoint.Get(id)
	if ep == nil {
		writeError(w, http.StatusNotFound, "entrypoint not found")
		return
	}
	if ep.Type() != entrypoint.TungoEntryPoint {
		writeError(w, http.StatusBadRequest, "rules applies to tungo entrypoints")
		return
	}
	setter, ok := ep.(entrypoint.RuleSetter)
	if !ok {
		writeError(w, http.StatusBadRequest, "entrypoint does not support rules")
		return
	}

	var req entrypointRulesRequest
	if !readJSON(w, r, &req) {
		return
	}
	if req.Rules == nil {
		writeError(w, http.StatusBadRequest, "rules is required")
		return
	}

	setter.SetRules(*req.Rules)
	event.Record(id, event.LevelInfo, "updated")
	if err := entrypoint.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}
	writeJSON(w, http.StatusOK, toTunnelResponse(ep))
}

type entrypointRuleGroupRequest struct {
	Name string `json:"name"`
}

// handleSwitchEntrypointRuleGroup switches the split's active rule group in
// place. The chain keeps running and only the next destination decision sees
// the new rules, so switching does not take the VPN device down.
func handleSwitchEntrypointRuleGroup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ep := entrypoint.Get(id)
	if ep == nil {
		writeError(w, http.StatusNotFound, "entrypoint not found")
		return
	}
	if ep.Type() != entrypoint.TungoEntryPoint {
		writeError(w, http.StatusBadRequest, "rule_groups applies to tungo entrypoints")
		return
	}
	setter, ok := ep.(entrypoint.RuleGroupSetter)
	if !ok {
		writeError(w, http.StatusBadRequest, "entrypoint does not support rule groups")
		return
	}
	var req entrypointRuleGroupRequest
	if !readJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if !setter.SetActiveRuleGroup(name) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown rule group %q", name))
		return
	}
	event.Record(id, event.LevelInfo, "updated")
	if err := entrypoint.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}
	writeJSON(w, http.StatusOK, toTunnelResponse(ep))
}

func handleUpdateEntrypoint(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	old := entrypoint.Get(id)
	if old == nil {
		writeError(w, http.StatusNotFound, "entrypoint not found")
		return
	}

	var req entrypointCreateRequest
	if !readJSON(w, r, &req) {
		return
	}

	// Use the type from request; default to old type if empty.
	epType := req.Type
	if epType == "" {
		epType = old.Type()
	}
	req.Type = epType

	// Capture what an omitted field means before validation and before Close
	// discards the old run. Rules is the field this request may leave alone (an
	// update form that never mentions it must not turn a split into "everything
	// direct"), the p2p-only fields are not inherited by a switch to a direct
	// upstream, and an omitted upstream block — or secret — keeps what is
	// stored. Validation runs after this so it judges the object that would be
	// built, not the request's holes.
	oldOpts := old.Options()
	resolveUpdateRequest(oldOpts, &req)

	if err := validateEntryPointRequest(epType, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Refused before the old entrypoint is closed: a replacement that cannot get
	// the device would otherwise take the running one down with it.
	if err := entrypoint.CheckTunDeviceFree(id); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	// The path owns the identity. The body ID is optional, and an update that
	// omits it must not create a replacement with an empty/new ID: a new ID would
	// make the UI's detail URL point at nothing.
	req.ID = id

	// The replacement is built before the old entrypoint lets go, so a request
	// the runtime cannot honor leaves the running one alone. It is also what the
	// hot path below compares against: the constructor is what applies the
	// defaults (name, MTU), so "nothing else changed" is exact rather than a
	// guess at which fields the form restated.
	opts := append([]tunnel.Option{
		tunnel.CreatedAtOption(oldOpts.CreatedAt),
	}, req.toOptions()...)

	ep := entrypoint.NewByType(epType, opts...)
	if ep == nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown entrypoint type: %s", epType))
		return
	}

	// A split list is a live object the chain resolves by name, so an edit that
	// changes nothing else is applied in place. Rebuilding instead would take the
	// VPN device down and back up — dropping every flow on it, and restarting
	// what the counters are measured against — for a change the running split can
	// take on its own.
	if rs, ok := old.(entrypoint.RuleSetter); ok && rulesOnlyUpdate(old, epType, oldOpts, ep) {
		if rgs, ok := old.(entrypoint.RuleGroupSetter); ok {
			rgs.SetRuleGroups(ruleGroupsFromJSON(derefRuleGroups(req.RuleGroups)), derefString(req.ActiveRuleGroup))
		} else {
			rs.SetRules(derefStrings(req.Rules))
		}
		event.Record(id, event.LevelInfo, "updated")
		if err := entrypoint.SaveConfig(); err != nil {
			slog.Error("save config", "err", err)
		}
		writeJSON(w, http.StatusOK, toTunnelResponse(old))
		return
	}

	// Every entrypoint type binds its own local address (and a p2p one also
	// claims a provider name on the shared host), so the old one has to let go
	// before the replacement can start.
	old.Close()

	ep.SetStats(old.Stats())
	ep.SetStatsBaseline(old.StatsBaseline())
	ep.Favorite(old.IsFavorite())
	entrypoint.PreserveRequestHistory(ep, old)

	// Swap, then start — the same order create and start use, and the only one
	// that works: the replacement has to be listed for an Android tun device to
	// be handed over (see Start). Starting it here *and* through Start would run
	// it twice: the second Run replaces the first's service (leaving it serving
	// forever with nobody to close it) and unregisters the provider name the
	// first one registered, closing the shared p2p host on the way out.
	// Delete's own Close is the repeat a second explicit old.Close() would only
	// duplicate — while the replacement is up, every extra Close is another
	// chance to unregister the name it now holds.
	entrypoint.Delete(id)

	entrypoint.Add(ep)
	event.Record(ep.ID(), event.LevelInfo, "updated")
	entrypoint.Start(r.Context(), ep)
	if err := entrypoint.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}

	writeJSON(w, http.StatusOK, toTunnelResponse(ep))
}

// rulesOnlyUpdate reports whether this update asks a running, healthy
// entrypoint of the same type for nothing but a new rule list — the edit that is
// applied in place instead of rebuilding the run. A request that changes the
// type is a rebuild whatever else it restates, and a stopped or failing
// entrypoint is rebuilt as it always was: saving one is also the way to make it
// start again.
func rulesOnlyUpdate(old entrypoint.EntryPoint, epType string, oldOpts tunnel.Options, next entrypoint.EntryPoint) bool {
	if epType != old.Type() || old.IsClosed() || old.Err() != nil || tunnel.IsServiceFailed(old) {
		return false
	}
	return sameRunOptions(oldOpts, next.Options())
}

// sameRunOptions reports whether two option sets describe the same run, which is
// what lets a rules-only edit be applied to a live entrypoint instead of
// rebuilding it. The rule list is left out on purpose — it is the field the edit
// is allowed to change — as are the identity, the creation time and the counters:
// those belong to the object, not to the request. ShareMode is compared as its
// normalized value, because the response already maps an unset mode to "auto"
// and a client that saves back what it read means the same thing. Everything else
// is compared as a whole, so a field added later cannot leak in as "unchanged":
// it forces the rebuild path until someone decides otherwise.
func sameRunOptions(a, b tunnel.Options) bool {
	for _, o := range []*tunnel.Options{&a, &b} {
		o.ID, o.CreatedAt = "", time.Time{}
		o.Rules = nil
		o.RuleGroups = nil
		o.ActiveRuleGroup = ""
		o.ShareMode = tunnel.NormalizeShareMode(o.ShareMode)
		o.Stats, o.StatsBaseline = config.ServiceStats{}, config.ServiceStats{}
	}
	return reflect.DeepEqual(a, b)
}

func handleDeleteEntrypoint(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ep := entrypoint.Get(id)
	if ep == nil {
		writeError(w, http.StatusNotFound, "entrypoint not found")
		return
	}

	if ep.Type() == entrypoint.P2PEntryPoint {
		// The key file is the entrypoint's identity: removed only on explicit
		// delete, so stop/start and update keep the same key.
		if err := tunnel.RemoveP2PKey(id); err != nil {
			slog.Error("remove p2p key", "id", id, "err", err)
		}
	}

	name := ep.Name()
	entrypoint.Delete(id)
	event.Seed(id, nil)
	event.Global(event.LevelWarn, "%s: deleted", name)
	if err := entrypoint.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func handleStartEntrypoint(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ep := entrypoint.Get(id)
	if ep == nil {
		writeError(w, http.StatusNotFound, "entrypoint not found")
		return
	}

	if err := entrypoint.CheckTunDeviceFree(id); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	if !ep.IsClosed() {
		// An entrypoint that failed (Run() error or service.StateFailed) is not
		// closed, but also not running — it's stuck. Close it to allow restart.
		if ep.Err() != nil || tunnel.IsServiceFailed(ep) {
			ep.Close()
		} else {
			writeError(w, http.StatusConflict, "entrypoint already running")
			return
		}
	}

	// Recreate and start
	newEP := entrypoint.NewByType(ep.Type(), tunnel.TunnelOptions(ep.Options())...)
	if newEP == nil {
		writeError(w, http.StatusInternalServerError, "unknown entrypoint type")
		return
	}

	newEP.SetStats(ep.Stats())
	newEP.SetStatsBaseline(ep.StatsBaseline())
	newEP.Favorite(ep.IsFavorite())
	entrypoint.PreserveRequestHistory(newEP, ep)

	// Same as create: listed first, then started (see Start).
	entrypoint.Set(newEP)
	event.Record(newEP.ID(), event.LevelInfo, "started")
	entrypoint.Start(r.Context(), newEP)
	if err := entrypoint.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}

	writeJSON(w, http.StatusOK, toTunnelResponse(newEP))
}

func handleStopEntrypoint(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ep := entrypoint.Get(id)
	if ep == nil {
		writeError(w, http.StatusNotFound, "entrypoint not found")
		return
	}

	if ep.IsClosed() {
		writeError(w, http.StatusConflict, "entrypoint already stopped")
		return
	}

	ep.Close()
	event.Record(id, event.LevelInfo, "stopped")
	if err := entrypoint.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}

	writeJSON(w, http.StatusOK, toTunnelResponse(ep))
}

func handleResetEntrypointStats(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ep := entrypoint.Get(id)
	if ep == nil {
		writeError(w, http.StatusNotFound, "entrypoint not found")
		return
	}

	kind := r.URL.Query().Get("kind")
	s := ep.Stats()
	bl := ep.StatsBaseline()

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
	ep.SetStatsBaseline(bl)
	if err := entrypoint.SaveConfig(); err != nil {
		slog.Error("save config", "err", err)
	}

	writeJSON(w, http.StatusOK, toTunnelResponse(ep))
}
