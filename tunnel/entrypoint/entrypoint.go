package entrypoint

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"sync"

	"github.com/go-gost/core/logger"
	xlogger "github.com/go-gost/x/logger"

	"github.com/go-gost/wisper/config"
	"github.com/go-gost/wisper/event"
	"github.com/go-gost/wisper/tunnel"
)

const (
	TCPEntryPoint = "tcp"
	UDPEntryPoint = "udp"
	P2PEntryPoint = "p2p"
	// TunEntryPoint is a spoke: this node owns a tun device whose IP packets
	// ride a p2p datagram tunnel to a hub's public key.
	TunEntryPoint = "tun"
	// TungoEntryPoint is a split spoke: this node owns a tun device whose flows
	// are terminated by a userspace stack, and each flow either rides a relay
	// request over a p2p tcp stream to the hub or is dialled directly.
	TungoEntryPoint = "tungo"
)

var (
	ErrEntryPointClosed = errors.New("entrypoint closed")
)

// EntryPoint is an alias for tunnel.Tunnel used by entrypoint types.
type EntryPoint = tunnel.Tunnel

// RuleSetter is an entrypoint whose split list can be replaced while it runs.
// The rules are a bypass object the chain resolves by name, so an edit changes
// the next destination decision and nothing else: no chain, no service and no
// device is rebuilt. The API uses it to apply a rules-only edit in place — a
// rebuilt device entrypoint would take the VPN down with it, dropping every flow
// on it for a change the running split can take on its own.
type RuleSetter interface {
	SetRules(rules []string)
}

// RuleGroupSetter is an entrypoint whose named split rule groups and active
// group can be replaced while it runs. A switch swaps only the active bypass
// rule set: the chain, service and device stay alive.
type RuleGroupSetter interface {
	SetRuleGroups(groups []tunnel.RuleGroup, active string)
	SetActiveRuleGroup(name string) bool
}

// restore starts one restored entrypoint, and closes it if it cannot start —
// the same fate a config load has always given a broken entrypoint. ctx carries
// the action id (Background on the config-load path, where no click exists) so
// a start's p2p seam calls can be joined with the action that caused it.
//
// The one exception is an Android device entrypoint — tun or tungo — whose
// device belongs to the app's VpnService. The app learns what device to build by
// reading this backend's /api/entrypoints, and this backend only starts listening
// once every restored entrypoint has been started (see Start) — so waiting
// inline for that device starves the very wait (tun.go's vpnDeviceWait) it
// depends on, and marks the entrypoint failed on every cold start. Starting it in
// the background lets the API answer, the VPN come up and the device arrive while
// the entrypoint is still waiting for it.
// serviceLog is the logger an entrypoint's service runs under. A restored
// entrypoint can start before any logger is configured -- in a test binary,
// or in a process whose config.Init has not run yet -- and core/logger's
// Default() is nil until logger.SetDefault is called. Falling back to a plain
// logger keeps the entrypoint running instead of panicking; config.Init sets
// the real default afterwards.
func serviceLog(name string) logger.Logger {
	l := logger.Default()
	if l == nil {
		l = xlogger.NewLogger()
	}
	return l.WithFields(map[string]any{
		"kind":    "service",
		"service": name,
	})
}

func restore(ctx context.Context, goos string, ep EntryPoint) {
	fail := func(err error) {
		if err != nil {
			slog.Error("start entrypoint", "name", ep.Name(), "err", err)
			event.Record(ep.ID(), event.LevelError, "start failed: %v", err)
			ep.Close()
		}
	}

	if restoreAsync(goos, ep) {
		go func() { fail(tunnel.RunWithContext(ctx, ep)) }()
		return
	}
	fail(tunnel.RunWithContext(ctx, ep))
}

// restoreAsync reports whether a restored entrypoint starts off the startup
// path: one that owns the app's VPN device on Android, and nothing else — a
// device elsewhere is local, and a p2p entrypoint binds a socket, so both are
// best reported at boot. Both device types (tun and tungo) wait for the same
// VpnService device, so both have the same reason to start in the background.
func restoreAsync(goos string, ep EntryPoint) bool {
	if goos != "android" {
		return false
	}
	switch ep.Type() {
	case TunEntryPoint, TungoEntryPoint:
		return true
	}
	return false
}

// Start begins an entrypoint that was just created, updated or started. It is
// restore's contract for that case: inline everywhere but an Android device
// entrypoint (tun or tungo), which runs in the background so the caller — an API
// handler, or the app's own restore — returns while the entrypoint is already
// listed. The app brings the device up for a *running* device entrypoint, and it
// cannot see one that has not been added yet, so a caller that blocks on the
// device starves the very wait it is in: Run's device wait expires and the start
// fails with "no device fd".
//
// ctx is the request's when the start came from the API: its action id rides
// the p2p seam calls the entrypoint makes. The Android device run is started off
// the request goroutine and outlives it, which is safe here — the seam reads
// the id for a log field and never honours cancellation.
//
// A start that cannot complete closes the entrypoint, which is how the callers'
// own Run error path reported it.
func Start(ctx context.Context, ep EntryPoint) {
	restore(ctx, runtime.GOOS, ep)
}

// CheckTunDeviceFree reports whether an entrypoint with this ID may use the tun
// device. Android gives an app a single VPN device, so a second entrypoint of
// either device type — tun or tungo — cannot work: both would read the same
// device and take each other's packets. The web API checks this before an answer,
// so a request that cannot work is refused with the name of the entrypoint
// holding the device — instead of being accepted and leaving the running one
// broken.
func CheckTunDeviceFree(id string) error {
	ownerID, ownerName := tunnel.TunDeviceOwner()
	if ownerID == "" || ownerID == id {
		return nil
	}
	return fmt.Errorf("the tun device is held by entrypoint (%s): stop it first", ownerName)
}

type entryPointList struct {
	list []EntryPoint
	mux  sync.RWMutex
}

var (
	entryPoints entryPointList
)

// Count returns the number of registered entrypoints.
func Count() int {
	entryPoints.mux.RLock()
	defer entryPoints.mux.RUnlock()
	return len(entryPoints.list)
}

// Add registers an entrypoint.
func Add(s EntryPoint) {
	entryPoints.mux.Lock()
	defer entryPoints.mux.Unlock()
	entryPoints.list = append(entryPoints.list, s)
}

// Set replaces an existing entrypoint by ID, preserving its favorite state.
func Set(s EntryPoint) {
	if s == nil {
		return
	}

	old := Get(s.ID())
	if old == nil {
		return
	}
	s.Favorite(old.IsFavorite())

	entryPoints.mux.Lock()
	defer entryPoints.mux.Unlock()

	for i, ep := range entryPoints.list {
		if ep != nil && ep.ID() == s.ID() {
			entryPoints.list[i] = s
		}
	}
}

// GetIndex returns the entrypoint at the given index.
func GetIndex(index int) EntryPoint {
	entryPoints.mux.RLock()
	defer entryPoints.mux.RUnlock()
	if index < 0 || index >= len(entryPoints.list) {
		return nil
	}
	return entryPoints.list[index]
}

// Get returns the entrypoint with the given ID.
func Get(id string) EntryPoint {
	entryPoints.mux.RLock()
	defer entryPoints.mux.RUnlock()

	for _, s := range entryPoints.list {
		if s != nil && s.ID() == id {
			return s
		}
	}
	return nil
}

// Delete removes and closes the entrypoint with the given ID. Event history is
// kept: the update path reuses Delete to swap the old entrypoint out, so
// clearing here would wipe the history of one merely being replaced. The delete
// handler clears it.
func Delete(id string) {
	entryPoints.mux.Lock()
	defer entryPoints.mux.Unlock()

	for i, s := range entryPoints.list {
		if s != nil && s.ID() == id {
			s.Close()
			entryPoints.list = append(entryPoints.list[:i], entryPoints.list[i+1:]...)
			return
		}
	}
}

// Restart recreates a single entrypoint so its new run re-reads what the old
// one captured when it started. The case that needs it is an Android tun
// entrypoint whose VpnService rebuilt the device underneath it: the fd the
// running run holds is closed, and only a fresh run asks for the new one. The
// old run is closed before the new one starts, so a device or a relay
// registration is never held by two runs at once; ID, options, favorite state
// and stats carry over. A stopped or unknown entrypoint is left alone and nil
// is returned.
func Restart(id string) EntryPoint {
	ep := Get(id)
	if ep == nil || ep.IsClosed() {
		return nil
	}

	// Captured before Close: the values are the old run's, and Close may clear
	// state a later call would read.
	opts := ep.Options()
	typ := ep.Type()
	stats := ep.Stats()
	statsBaseline := ep.StatsBaseline()

	ep.Close()

	newEP := createEntryPoint(typ, opts)
	if newEP == nil {
		return nil
	}
	PreserveRequestHistory(newEP, ep)

	// The replacement re-reads what the old run captured when it started, but
	// the counters stay the old run's: dropping them while keeping a
	// post-reset baseline pins the displayed totals at zero (the underflow
	// guard) while the rates keep moving.
	newEP.SetStats(stats)
	newEP.SetStatsBaseline(statsBaseline)

	// Set preserves the favorite state from the entrypoint it replaces.
	Set(newEP)
	// The caller is a device event on the VpnService's own thread, which must
	// not wait for the new run — an Android tun run never returns, and unlike a
	// boot restore there is no caller waiting to report a start failure: restore
	// logs it and closes the run itself.
	go Start(context.Background(), newEP)
	return newEP
}

// RestartRunning recreates all running entrypoints so they pick up the current
// config (e.g. a changed server address). Stopped entrypoints are left as-is.
// Endpoints are closed before new ones start to avoid conflicts on the relay
// server (same tunnel ID cannot be registered twice concurrently).
func RestartRunning() { restartRunning(nil) }

// RestartP2PRunning recreates the running entrypoints that consume the shared
// p2p host — p2p, tun and tungo entrypoints — so they come back on a new identity
// after tunnel.ResetP2PIdentity. Other entrypoint types are left untouched.
func RestartP2PRunning() {
	restartRunning(consumesP2PHost)
}

// consumesP2PHost reports whether restarting this entrypoint is required by a
// rotation of the p2p identity. A tungo with a direct upstream has no such
// identity, and restarting it would drop every flow on its device for nothing.
func consumesP2PHost(ep EntryPoint) bool {
	switch ep.Type() {
	case P2PEntryPoint, TunEntryPoint:
		return true
	case TungoEntryPoint:
		return ep.Options().Peer != ""
	}
	return false
}

// restartRunning applies the restart to every running entrypoint match accepts
// (all of them when match is nil). One pass collects and closes, the next
// starts replacements, so a restart never has two endpoints with the same ID
// registered at once.
func restartRunning(match func(EntryPoint) bool) {
	type restartInfo struct {
		index         int
		old           EntryPoint
		opts          tunnel.Options
		fav           bool
		stats         config.ServiceStats
		statsBaseline config.ServiceStats
	}

	var pending []restartInfo

	// Phase 1: close all running entrypoints and collect their info.
	for i := 0; i < Count(); i++ {
		ep := GetIndex(i)
		if ep == nil || ep.IsClosed() || (match != nil && !match(ep)) {
			continue
		}
		pending = append(pending, restartInfo{
			index:         i,
			old:           ep,
			opts:          ep.Options(),
			fav:           ep.IsFavorite(),
			stats:         ep.Stats(),
			statsBaseline: ep.StatsBaseline(),
		})
		ep.Close()
	}

	// Phase 2: start new entrypoints with the updated config.
	for _, p := range pending {
		// This literal is what a restart re-reads, so a field a run uses that is
		// missing here is silently lost — for a tungo entrypoint's rules the split
		// comes back as "everything direct", with no error and no event to say so.
		newEP := createEntryPoint(entryPoints.list[p.index].Type(), tunnel.Options{
			ID:              p.opts.ID,
			Name:            p.opts.Name,
			Endpoint:        p.opts.Endpoint,
			Hostname:        p.opts.Hostname,
			Username:        p.opts.Username,
			Password:        p.opts.Password,
			EnableTLS:       p.opts.EnableTLS,
			Keepalive:       p.opts.Keepalive,
			TTL:             p.opts.TTL,
			RecordMode:      p.opts.RecordMode,
			Peer:            p.opts.Peer,
			Protocol:        p.opts.Protocol,
			Peers:           p.opts.Peers,
			Net:             p.opts.Net,
			MTU:             p.opts.MTU,
			DeviceName:      p.opts.DeviceName,
			Routes:          p.opts.Routes,
			DNS:             p.opts.DNS,
			ShareLAN:        p.opts.ShareLAN,
			ShareMode:       p.opts.ShareMode,
			BlockedPeers:    p.opts.BlockedPeers,
			Direct:          p.opts.Direct,
			Rules:           p.opts.Rules,
			RuleGroups:      tunnel.CloneRuleGroups(p.opts.RuleGroups),
			ActiveRuleGroup: p.opts.ActiveRuleGroup,
			DisableUDP:      p.opts.DisableUDP,
			CreatedAt:       p.opts.CreatedAt,
			StatsBaseline:   p.statsBaseline,
		})
		if newEP == nil {
			continue
		}
		PreserveRequestHistory(newEP, p.old)

		newEP.SetStats(p.stats)
		newEP.SetStatsBaseline(p.statsBaseline)
		newEP.Favorite(p.fav)

		Set(newEP)
		Start(context.Background(), newEP)
	}

	if len(pending) > 0 {
		if err := SaveConfig(); err != nil {
			slog.Error("save config", "err", err)
		}
	}
}

// LoadConfig loads entrypoints from the persisted configuration.
func LoadConfig() {
	for _, cfg := range config.Get().EntryPoints {
		if cfg == nil {
			continue
		}

		ep := createEntryPoint(cfg.Type, tunnel.Options{
			ID:              cfg.ID,
			Name:            cfg.Name,
			Endpoint:        cfg.Endpoint,
			Hostname:        cfg.Hostname,
			Username:        cfg.Username,
			Password:        cfg.Password,
			EnableTLS:       cfg.EnableTLS,
			Keepalive:       cfg.Keepalive,
			TTL:             cfg.TTL,
			RecordMode:      cfg.RecordMode,
			Peer:            cfg.Peer,
			Protocol:        cfg.Protocol,
			Peers:           cfg.Peers,
			Net:             cfg.Net,
			MTU:             cfg.MTU,
			DeviceName:      cfg.DeviceName,
			Routes:          cfg.Routes,
			DNS:             cfg.DNS,
			ShareLAN:        cfg.ShareLAN,
			ShareMode:       cfg.ShareMode,
			BlockedPeers:    cfg.BlockedPeers,
			Direct:          cfg.Direct,
			Rules:           cfg.Rules,
			RuleGroups:      tunnel.RuleGroupsFromConfig(cfg.RuleGroups),
			ActiveRuleGroup: cfg.ActiveRuleGroup,
			DisableUDP:      !config.UDPEnabled(cfg.UDP),
			Upstream:        tunnel.UpstreamFromConfig(cfg.Upstream),
			CreatedAt:       cfg.CreatedAt,
			Stats:           cfg.Stats,
			StatsBaseline:   cfg.StatsBaseline,
		})
		if ep == nil {
			continue
		}

		event.Seed(cfg.ID, cfg.Events)

		if cfg.Closed {
			ep.Close()
		} else {
			restore(context.Background(), runtime.GOOS, ep)
		}

		ep.Favorite(cfg.Favorite)
		Add(ep)
	}
}

// SaveConfig persists all entrypoint states to disk.
func SaveConfig() error {
	cfg := config.Get()
	cfg.EntryPoints = nil

	for i := 0; i < Count(); i++ {
		ep := GetIndex(i)
		if ep == nil {
			continue
		}

		opts := ep.Options()

		cfg.EntryPoints = append(cfg.EntryPoints, &config.Tunnel{
			ID:              ep.ID(),
			Name:            ep.Name(),
			Type:            ep.Type(),
			Endpoint:        ep.Entrypoint(),
			Hostname:        opts.Hostname,
			Username:        opts.Username,
			Password:        opts.Password,
			EnableTLS:       opts.EnableTLS,
			Keepalive:       opts.Keepalive,
			TTL:             opts.TTL,
			RecordMode:      opts.RecordMode,
			Peer:            opts.Peer,
			Protocol:        opts.Protocol,
			Net:             opts.Net,
			MTU:             opts.MTU,
			DeviceName:      opts.DeviceName,
			Routes:          opts.Routes,
			DNS:             opts.DNS,
			ShareLAN:        opts.ShareLAN,
			ShareMode:       opts.ShareMode,
			BlockedPeers:    opts.BlockedPeers,
			Direct:          opts.Direct,
			Rules:           opts.Rules,
			RuleGroups:      tunnel.RuleGroupsToConfig(opts.RuleGroups),
			ActiveRuleGroup: opts.ActiveRuleGroup,
			UDP:             config.UDPConfigValue(opts.DisableUDP),
			Upstream:        opts.Upstream.ToConfig(),
			Favorite:        ep.IsFavorite(),
			Closed:          ep.IsClosed(),
			CreatedAt:       opts.CreatedAt,
			Stats:           ep.Stats(),
			StatsBaseline:   ep.StatsBaseline(),
			Events:          event.List(ep.ID()),
		})
	}

	cfg.Events = event.ListGlobal()

	config.Set(cfg)

	if err := cfg.Write(); err != nil {
		slog.Error("write config", "err", err)
		return err
	}
	return nil
}

// NewByType constructs an entrypoint of the given type; nil for an unknown
// type. It is the single place the type strings map to constructors.
func NewByType(st string, options ...tunnel.Option) EntryPoint {
	switch st {
	case TCPEntryPoint:
		return NewTCPEntryPoint(options...)
	case UDPEntryPoint:
		return NewUDPEntryPoint(options...)
	case P2PEntryPoint:
		return NewP2PEntryPoint(options...)
	case TunEntryPoint:
		return NewTunEntryPoint(options...)
	case TungoEntryPoint:
		return NewTungoEntryPoint(options...)
	}
	return nil
}

func createEntryPoint(st string, opts tunnel.Options) (ep EntryPoint) {
	options := append(tunnel.TunnelOptions(opts), tunnel.StatsBaselineOption(opts.StatsBaseline))

	ep = NewByType(st, options...)
	if ep == nil {
		return nil
	}

	ep.SetStats(opts.Stats)
	ep.SetStatsBaseline(opts.StatsBaseline)
	return
}
