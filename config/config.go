package config

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-gost/core/logger"
	"github.com/go-gost/p2p"
	"github.com/go-gost/wisper/event"
	xconfig "github.com/go-gost/x/config"
	logger_parser "github.com/go-gost/x/config/parsing/logger"
	"gopkg.in/yaml.v3"
)

const (
	configFile = "wisper.yaml"
	backupFile = "wisper.yaml.bak"
	logFile    = "wisper.log"
)

// writeMu serializes all config file writes to prevent concurrent file corruption.
var writeMu sync.Mutex

// renameFile is os.Rename in production. The publish failure path — the old
// config must survive a write that cannot be committed — is only reachable by
// making the rename fail.
var renameFile = os.Rename

// preserveFile moves an unreadable config aside. It is a separate seam from
// renameFile so a test can fail only that step.
var preserveFile = os.Rename

// configNow is time.Now in production; tests pin the corrupt-copy timestamp.
var configNow = time.Now

var (
	configDir string
	logOutput string
	logLevel  string
)

func init() {
	config.Store(&Config{})
}

// Option configures the Init behavior.
type Option func(*options)

type options struct {
	configDir string
	logOutput string
	logLevel  string
}

// WithConfigDir sets an explicit config directory for Init().
// When empty (the default), Init() uses os.UserConfigDir() + "/wisper".
func WithConfigDir(dir string) Option {
	return func(o *options) {
		o.configDir = dir
	}
}

// WithLogOutput overrides the configured log output for this run: "stderr",
// "stdout", "none", or a file path. Empty keeps the config file's setting.
func WithLogOutput(output string) Option {
	return func(o *options) {
		o.logOutput = output
	}
}

// WithLogLevel overrides the configured log level for this run: debug, info,
// warn, or error. Empty keeps the config file's setting.
func WithLogLevel(level string) Option {
	return func(o *options) {
		o.logLevel = level
	}
}

// Dir returns the configuration directory: the one Init() was given — on
// Android the app's files directory, since there is neither $XDG_CONFIG_HOME nor
// $HOME — or the resolved default when Init() has not run.
func Dir() string {
	if configDir != "" {
		return configDir
	}
	return resolveConfigDir("")
}

// resolveConfigDir picks the configuration directory: an explicit one wins,
// otherwise $XDG_CONFIG_HOME (or $HOME)/wisper, falling back to the working
// directory when the environment defines neither.
func resolveConfigDir(explicit string) string {
	if explicit != "" {
		return explicit
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		slog.Error(fmt.Sprintf("configDir: %v", err))
	}
	if dir == "" {
		dir, _ = os.Getwd()
	}
	return filepath.Join(dir, "wisper")
}

// Init initializes the configuration directory and loads config.
func Init(opts ...Option) {
	o := &options{}
	for _, opt := range opts {
		opt(o)
	}

	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{AddSource: true})))

	logOutput, logLevel = o.logOutput, o.logLevel

	configDir = resolveConfigDir(o.configDir)
	if err := os.MkdirAll(configDir, 0755); err != nil {
		slog.Error(fmt.Sprintf("mkdir config dir: %v", err))
	}

	slog.Info(fmt.Sprintf("configDir: %s", configDir))

	cfg := Get()
	mainExisted := false
	if _, err := os.Stat(filepath.Join(configDir, configFile)); err == nil {
		mainExisted = true
	}
	recovered, loadErr := cfg.load()
	var writeErr error
	if !recovered {
		// Write the defaults when there is no main file to publish over. A
		// corrupt one was moved aside by load; one that could not be moved is
		// still there and must not be overwritten.
		if _, err := os.Stat(filepath.Join(configDir, configFile)); os.IsNotExist(err) {
			writeErr = cfg.Write()
		}
	}
	Set(cfg)
	event.SeedGlobal(cfg.Events)

	initLog()

	// After initLog: the configured sink is what Android can read (its stdout
	// goes nowhere), so a load failure has to be reported here, not above.
	switch {
	case loadErr == nil:
	case recovered:
		slog.Warn("config restored from backup", "cause", loadErr)
	default:
		if mainExisted {
			slog.Error("load config", "err", loadErr)
		}
	}
	if writeErr != nil {
		slog.Error("write config", "err", writeErr)
	}
}

func initLog() {
	cfg := Get().Log
	if cfg == nil {
		logDir := filepath.Join(configDir, "logs")
		if err := os.MkdirAll(logDir, 0755); err != nil {
			slog.Error(fmt.Sprintf("mkdir log dir: %v", err))
		}
		slog.Info(fmt.Sprintf("log dir: %s", logDir))

		cfg = &xconfig.LogConfig{
			Output: filepath.Join(logDir, logFile),
			Level:  string(logger.InfoLevel),
			Format: string(logger.JSONFormat),
			Rotation: &xconfig.LogRotationConfig{
				MaxSize:    10,
				MaxAge:     7,
				MaxBackups: 10,
				LocalTime:  true,
			},
		}
	} else {
		// Get() shares the Log pointer with the stored config, and the
		// overrides below must not be written back to wisper.yaml.
		c := *cfg
		cfg = &c
	}

	// Per-run overrides for container and debug runs, e.g. docker logs.
	if logOutput != "" {
		cfg.Output = logOutput
	}
	if logLevel != "" {
		cfg.Level = logLevel
	}

	logger.SetDefault(logger_parser.ParseLogger(&xconfig.LoggerConfig{Log: cfg}))

	// One pipeline for the whole process: gost's components keep their logger,
	// everything written with slog (wisper's own code and the embedded p2p
	// library) lands in the same place, at the same level.
	setDefaultSlog(logger.Default())
}

// LogFile returns the path the process logs to, or "" when the output is not a
// file (stderr, stdout, none). Rotation keeps the current file at this path;
// older segments sit next to it.
func LogFile() string {
	output := logOutput
	if output == "" {
		cfg := Get().Log
		if cfg == nil {
			// What initLog() falls back to when nothing is configured.
			return filepath.Join(Dir(), "logs", logFile)
		}
		output = cfg.Output
	}

	switch output {
	case "", "none", "null", "stdout", "stderr":
		return ""
	}
	return output
}

// LogLevel returns the level the running logger filters at: the per-run
// override when there is one, otherwise the configured level.
func LogLevel() string {
	if logLevel != "" {
		return logLevel
	}
	if cfg := Get().Log; cfg != nil && cfg.Level != "" {
		return cfg.Level
	}
	return string(logger.InfoLevel)
}

// SetLogLevel switches the running logger's level for this process only: the
// stored config keeps its own value, the way the -log.level override does, so
// a restart returns to the level in wisper.yaml.
func SetLogLevel(level string) error {
	lvl := strings.ToLower(strings.TrimSpace(level))
	switch logger.LogLevel(lvl) {
	case logger.TraceLevel, logger.DebugLevel, logger.InfoLevel,
		logger.WarnLevel, logger.ErrorLevel, logger.FatalLevel:
	default:
		return fmt.Errorf("invalid log level %q", level)
	}

	logLevel = lvl
	// ponytail: this builds a second writer on the same file. Two rotating
	// writers can misplace a segment, they do not lose lines; flip the level
	// in place if x/logger ever exposes its LevelVar.
	initLog()
	return nil
}

var (
	config atomic.Value
)

// Get returns a deep copy of the current configuration.
func Get() *Config {
	c := config.Load().(*Config)
	return deepCopyConfig(c)
}

// Set stores the configuration.
func Set(c *Config) {
	if c == nil {
		c = &Config{}
	}
	config.Store(c)
}

// Settings holds application settings.
type Settings struct {
	// Server address (default: wisper.gost.run).
	Server string
	// Public entrypoint address (default: gost.run).
	Entrypoint string
	// Skip TLS certificate verification for the tunnel server.
	Insecure      bool
	Lang          string
	Theme         string
	StatsInterval int `yaml:"stats_interval,omitempty" json:"stats_interval,omitempty"`
	// Inspector API URL (e.g., http://inspector:8000). Empty = disabled.
	InspectorURL string `yaml:"inspector_url,omitempty" json:"inspector_url,omitempty"`
	// P2P holds the private p2p mode settings (DERP relay).
	P2P *P2PSettings `yaml:",omitempty" json:"p2p,omitempty"`
}

// P2PSettings holds the deployment-level p2p host settings: the DERP relay, its
// TLS options, and the direct path. Per-tunnel p2p tunnels share them; the
// tunnel's own config carries only its local backend address.
type P2PSettings struct {
	// Derp is the DERP relay URL (wss://host/derp). Required for p2p tunnels.
	Derp string `yaml:",omitempty" json:"derp"`
	// Secure verifies the relay's TLS certificate (nil = true).
	Secure *bool `yaml:",omitempty" json:"secure,omitempty"`
	// CAFile is a PEM CA file to trust the relay's self-signed certificate.
	CAFile string `yaml:"caFile,omitempty" json:"ca_file,omitempty"`
	// Stun is the STUN server (host:port) for the IPv4 direct path. Empty
	// derives it from the relay's host (see P2PStunAddr); the IPv6 direct path
	// needs no STUN.
	Stun string `yaml:",omitempty" json:"stun,omitempty"`
	// Direct attempts a direct (hole-punched) path, falling back to the relay.
	// nil = true.
	Direct *bool `yaml:",omitempty" json:"direct,omitempty"`
	// IPv6 enables the IPv6 direct-path family: the egress probe, the v6
	// candidates and the peer capability bit. nil = false, so an unconfigured
	// host never probes or advertises IPv6.
	IPv6 *bool `yaml:"ipv6,omitempty" json:"ipv6,omitempty"`
	// Transport selects the p2p data plane: "kcp" (the default when empty) or
	// "quic". It is global for the host and read when the host is built.
	Transport string `yaml:"transport,omitempty" json:"transport,omitempty"`
	// QUIC tunes the QUIC data plane; ignored when Transport is kcp. Empty
	// fields keep p2p's built-in defaults.
	QUIC *QUICSettings `yaml:"quic,omitempty" json:"quic,omitempty"`
	// Timeouts carries the p2p session timings exposed by the UI. Only the
	// smux keepalive is exposed; other p2p timings remain config-only.
	Timeouts *P2PTimeoutsSettings `yaml:"timeouts,omitempty" json:"timeouts,omitempty"`
	// Faults injects deliberate transport failures on the shared host (debug
	// only — see p2p.FaultsConfig). Nil or zero means nothing is injected.
	Faults *p2p.FaultsConfig `yaml:"faults,omitempty" json:"faults,omitempty"`
	// Punch selects the cone-random punch fallback on the shared host. Nil,
	// empty or "off" leaves the existing direct path unchanged.
	Punch *PunchSettings `yaml:"punch,omitempty" json:"punch,omitempty"`
}

// maxPunchWindow mirrors p2p's cap for both socketWindow and seedGrace.
const maxPunchWindow = 60 * time.Second

// PunchSettings is the JSON/YAML form of p2p.PunchConfig. Durations are strings
// so the settings file and API stay human-readable; P2PConfig parses them.
// Empty fields keep p2p's built-in defaults. Numeric upper bounds are left to
// p2p's resolver, which clamps the port and socket budgets.
type PunchSettings struct {
	Mode        string `yaml:"mode,omitempty" json:"mode,omitempty"`
	AfterRounds int    `yaml:"afterRounds,omitempty" json:"after_rounds,omitempty"`
	SprayPorts  int    `yaml:"sprayPorts,omitempty" json:"spray_ports,omitempty"`
	SprayEvery  string `yaml:"sprayEvery,omitempty" json:"spray_every,omitempty"`
	Sockets     int    `yaml:"sockets,omitempty" json:"sockets,omitempty"`
	// SocketWindow and SeedGrace are durations, e.g. "20s" and "500ms".
	SocketWindow string `yaml:"socketWindow,omitempty" json:"socket_window,omitempty"`
	SeedGrace    string `yaml:"seedGrace,omitempty" json:"seed_grace,omitempty"`
}

// Validate rejects punch values that p2p would refuse when the host is built,
// so a bad settings save fails before the host is replaced. Nil, empty and
// "off" blocks are valid and disable the fallback.
func (p *PunchSettings) Validate() error {
	if p == nil || p.Mode == "" || p.Mode == "off" {
		return nil
	}
	switch p.Mode {
	case "spray", "sockets":
	default:
		return fmt.Errorf("punch.mode: unknown mode %q (want spray or sockets)", p.Mode)
	}
	if p.AfterRounds < 0 {
		return fmt.Errorf("punch.afterRounds must not be negative")
	}
	if p.SprayPorts < 0 {
		return fmt.Errorf("punch.sprayPorts must not be negative")
	}
	if p.Sockets < 0 {
		return fmt.Errorf("punch.sockets must not be negative")
	}

	sprayEvery, socketWindow, seedGrace, err := p.durations()
	if err != nil {
		return err
	}
	if sprayEvery < 0 {
		return fmt.Errorf("punch.sprayEvery must not be negative")
	}
	if sprayEvery > 0 && sprayEvery < time.Second {
		return fmt.Errorf("punch.sprayEvery (%s) must be at least %s", sprayEvery, time.Second)
	}
	if socketWindow < 0 {
		return fmt.Errorf("punch.socketWindow must not be negative")
	}
	checkWindow := func(name string, d time.Duration) error {
		if d > maxPunchWindow {
			return fmt.Errorf("punch.%s (%s) must be at most %s", name, d, maxPunchWindow)
		}
		return nil
	}
	if err := checkWindow("socketWindow", socketWindow); err != nil {
		return err
	}
	if seedGrace < 0 {
		return fmt.Errorf("punch.seedGrace must not be negative")
	}
	return checkWindow("seedGrace", seedGrace)
}

// P2PConfig converts the settings into p2p's wire-independent config. Nil,
// empty and "off" blocks return nil so p2p keeps its existing direct path.
func (p *PunchSettings) P2PConfig() (*p2p.PunchConfig, error) {
	if p == nil || p.Mode == "" || p.Mode == "off" {
		return nil, nil
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	sprayEvery, socketWindow, seedGrace, err := p.durations()
	if err != nil {
		return nil, err
	}
	return &p2p.PunchConfig{
		Mode:         p.Mode,
		AfterRounds:  p.AfterRounds,
		SprayPorts:   p.SprayPorts,
		SprayEvery:   sprayEvery,
		Sockets:      p.Sockets,
		SocketWindow: socketWindow,
		SeedGrace:    seedGrace,
	}, nil
}

func (p *PunchSettings) durations() (sprayEvery, socketWindow, seedGrace time.Duration, err error) {
	parse := func(name, raw string) (time.Duration, error) {
		if raw == "" {
			return 0, nil
		}
		d, parseErr := time.ParseDuration(raw)
		if parseErr != nil {
			return 0, fmt.Errorf("punch.%s: %w", name, parseErr)
		}
		return d, nil
	}
	if sprayEvery, err = parse("sprayEvery", p.SprayEvery); err != nil {
		return
	}
	if socketWindow, err = parse("socketWindow", p.SocketWindow); err != nil {
		return
	}
	seedGrace, err = parse("seedGrace", p.SeedGrace)
	return
}

// QUICSettings is the JSON/YAML form of the QUIC tuning block. Durations are
// strings so the settings file and API stay human-readable; the tunnel parses
// them into p2p.QUICConfig.
type QUICSettings struct {
	MTU              int    `yaml:"mtu,omitempty" json:"mtu,omitempty"`
	RelayBatchBytes  int    `yaml:"relay_batch_bytes,omitempty" json:"relay_batch_bytes,omitempty"`
	RelayFlush       string `yaml:"relay_flush,omitempty" json:"relay_flush,omitempty"`
	KeepAlive        string `yaml:"keep_alive,omitempty" json:"keep_alive,omitempty"`
	Idle             string `yaml:"idle,omitempty" json:"idle,omitempty"`
	HandshakeTimeout string `yaml:"handshake_timeout,omitempty" json:"handshake_timeout,omitempty"`
}

// P2PTimeoutsSettings is the UI-facing subset of p2p.TimeoutsConfig. Only the
// smux keepalive is exposed; the other timings stay config-file only.
type P2PTimeoutsSettings struct {
	Smux *SmuxSettings `yaml:"smux,omitempty" json:"smux,omitempty"`
}

// SmuxSettings is the KCP session's smux keepalive. Empty fields keep p2p's
// built-in 3s/15s defaults.
type SmuxSettings struct {
	Interval string `yaml:"interval,omitempty" json:"interval,omitempty"`
	Timeout  string `yaml:"timeout,omitempty" json:"timeout,omitempty"`
}

// Upstream is a tungo entrypoint's direct exit: the gost relay server its flows
// are dialled through when no p2p peer is configured. An entrypoint with a peer
// has no upstream — that path is fixed to relay over the tunnel's own tcp
// stream.
type Upstream struct {
	Addr       string `yaml:"addr,omitempty" json:"addr,omitempty"`
	Transport  string `yaml:"transport,omitempty" json:"transport,omitempty"`
	ServerName string `yaml:"server_name,omitempty" json:"server_name,omitempty"`
	Insecure   bool   `yaml:"insecure,omitempty" json:"insecure,omitempty"`
	Path       string `yaml:"path,omitempty" json:"path,omitempty"`
	Username   string `yaml:"username,omitempty" json:"username,omitempty"`
	Password   string `yaml:"password,omitempty" json:"password,omitempty"`
}

// RuleGroup is one named set of tungo split rules persisted with its
// entrypoint. The active group is named by Tunnel.ActiveRuleGroup.
type RuleGroup struct {
	Name  string   `yaml:"name" json:"name"`
	Rules []string `yaml:"rules,omitempty" json:"rules,omitempty"`
}

// Tunnel holds the persistent state of a single tunnel or entrypoint.
type Tunnel struct {
	ID          string
	Name        string
	Type        string
	Endpoint    string
	Prefix      string `yaml:",omitempty"`
	Hostname    string `yaml:",omitempty"`
	Username    string `yaml:",omitempty"`
	Password    string `yaml:",omitempty"`
	EnableTLS   bool   `yaml:"enableTLS,omitempty"`
	RewriteHost bool   `yaml:"rewriteHost,omitempty"`
	FileUpload  bool   `yaml:"fileUpload,omitempty"`
	Keepalive   bool   `yaml:",omitempty"`
	TTL         int    `yaml:"ttl,omitempty"`

	// RecordMode controls traffic recording: "full", "headers", "off".
	RecordMode string `yaml:"record_mode,omitempty"`

	// Peer is the remote peer's base64 public key (p2p entrypoints).
	Peer string `yaml:",omitempty" json:"peer,omitempty"`

	// Protocol is a p2p entrypoint's inner protocol: "tcp" (the default when
	// empty) or "udp".
	Protocol string `yaml:",omitempty" json:"protocol,omitempty"`

	// Peers is a p2p tunnel's inbound allowlist: the base64 public keys whose
	// streams are routed to it. Empty means no traffic is routed (the tunnel
	// runs but is unreachable).
	Peers []string `yaml:"peers,omitempty" json:"peers,omitempty"`

	// PeerAliases labels each allowlisted key for display (key → alias), so
	// the UI shows a short name instead of the key itself. Entries are
	// generated on demand — see NormalizePeerAliases.
	PeerAliases map[string]string `yaml:"peer_aliases,omitempty" json:"peer_aliases,omitempty"`

	// PeerDisabled lists allowlisted keys that are switched off: they stay in
	// Peers (and on the peers page) but hold no route, so their new streams are
	// closed while established ones drain. Empty means every peer is enabled.
	PeerDisabled []string `yaml:"peer_disabled,omitempty" json:"peer_disabled,omitempty"`

	// PeerIPs is a tun hub's address assignment: peer key → the comma-separated
	// host addresses that peer may claim. Empty means the hub allocates nothing and
	// every registration is refused.
	PeerIPs map[string]string `yaml:"peer_ips,omitempty" json:"peer_ips,omitempty"`

	// BlockedPeers is a tun spoke's local inbound block list (peer keys). It is
	// independent of the hub's allowlist: the peer stays a member, this device
	// drops its traffic in both directions.
	BlockedPeers []string `yaml:"blocked_peers,omitempty" json:"blocked_peers,omitempty"`

	// Direct enables a tun spoke's mesh data path. False keeps the existing
	// single-hub client path; true keeps the hub as fallback while member tun
	// traffic may use on-demand direct links.
	Direct bool `yaml:"direct,omitempty" json:"direct,omitempty"`

	// Net is a tun device's address: a CIDR, or several comma-separated. It is
	// what the device advertises (and, for a spoke, what it registers with the
	// hub's tun server).
	Net string `yaml:",omitempty" json:"net,omitempty"`

	// MTU is the tun device's MTU. 0 selects wisper's 1300-byte default.
	MTU int `yaml:"mtu,omitempty" json:"mtu,omitempty"`

	// DeviceName is the tun device's name. Empty lets the kernel choose.
	DeviceName string `yaml:"device_name,omitempty" json:"device_name,omitempty"`

	// Routes are the subnets routed through the device, comma-separated
	// "cidr [gw]" pairs: for a spoke, what to send into the tunnel (0.0.0.0/0
	// for a full tunnel); for a hub, only subnets behind one of its spokes.
	Routes string `yaml:",omitempty" json:"routes,omitempty"`

	// DNS is the device's DNS servers, comma-separated.
	DNS string `yaml:",omitempty" json:"dns,omitempty"`

	// RuleGroups are a tungo entrypoint's named split lists, each a set of
	// destinations that go through the tunnel while everything else is dialled
	// directly. Rules stays as the active group's list for older readers.
	RuleGroups []RuleGroup `yaml:"rule_groups,omitempty" json:"rule_groups,omitempty"`

	// ActiveRuleGroup names the RuleGroups entry the split currently uses.
	ActiveRuleGroup string `yaml:"active_rule_group,omitempty" json:"active_rule_group,omitempty"`

	// Rules is a tungo entrypoint's split list: the destinations that go
	// through the tunnel, while everything else is dialled directly. It is a
	// whitelist, so an empty list sends all traffic direct. An edit is applied
	// to the running entrypoint in place — editing the list does not rebuild the
	// entrypoint, so the device is not taken down.
	Rules []string `yaml:"rules,omitempty" json:"rules,omitempty"`

	// UDP is a tungo entrypoint's UDP sniffing switch: nil or true keeps UDP
	// sniffing on, false leaves UDP to IP/CIDR rules only. Nil is written as
	// absent so configs predating the switch keep the default-on behavior.
	UDP *bool `yaml:"udp,omitempty" json:"udp,omitempty"`

	// Upstream is a tungo entrypoint's direct exit: the relay server dialled
	// when Peer is empty. Nil for every other type and for a p2p entrypoint.
	Upstream *Upstream `yaml:"upstream,omitempty" json:"upstream,omitempty"`

	// ShareLAN lists the hub-side LAN subnets a tun hub shares with its
	// spokes, comma-separated CIDRs. Empty disables sharing.
	ShareLAN string `yaml:"share_lan,omitempty" json:"share_lan,omitempty"`

	// ShareMode pins the sharing implementation: auto (default), kernel, or
	// userspace. Auto tries the kernel path and falls back with an event.
	ShareMode string `yaml:"share_mode,omitempty" json:"share_mode,omitempty"`

	// LanAllow is the hub-side policy for the LANs a spoke may claim:
	// "key=cidr" rows naming the supernets that spoke may claim inside. A
	// spoke with no row claims nothing.
	LanAllow string `yaml:"lan_allow,omitempty" json:"lan_allow,omitempty"`

	// LanRoutes is the hub's own routes, each a
	// "cidr [via addr] [allow=keys]" spec resolved against the spokes'
	// assigned addresses.
	LanRoutes []string `yaml:"lan_routes,omitempty" json:"lan_routes,omitempty"`

	// Events is this object's recent history, oldest first. Runtime state, like
	// Stats: SaveConfig rewrites it on every stats tick.
	Events []event.Event `yaml:"events,omitempty"`

	Stats         ServiceStats
	StatsBaseline ServiceStats `yaml:"stats_baseline,omitempty"`
	Favorite      bool
	Closed        bool
	CreatedAt     time.Time
}

// UDPEnabled reads a persisted tungo UDP switch: an absent value means on.
func UDPEnabled(p *bool) bool {
	return p == nil || *p
}

// UDPConfigValue renders a tungo UDP switch for persistence: only "off" is
// written, so an old config without the key still loads as enabled.
func UDPConfigValue(disabled bool) *bool {
	if !disabled {
		return nil
	}
	off := false
	return &off
}

// Config is the root configuration file structure.
type Config struct {
	Settings    *Settings
	Tunnels     []*Tunnel
	EntryPoints []*Tunnel

	// Events is the global history: host-level events and deletions, shown on
	// the settings page's events sub-page.
	Events []event.Event `yaml:"events,omitempty"`

	Log *xconfig.LogConfig
}

// load reads the main config file, falling back to the backup when the main
// file is missing or corrupt. It returns recovered=true when the backup was
// the source (the main file has already been rewritten from it). A non-nil
// error describes what was wrong with the main file, or, when neither file
// yielded a config, both failures; the receiver is empty in that case.
func (c *Config) load() (recovered bool, err error) {
	path := filepath.Join(configDir, configFile)
	loaded, err := loadConfigFile(path)
	if err == nil {
		*c = *loaded
		return false, nil
	}

	switch {
	case os.IsNotExist(err):
		// No main file: the backup (if any) is the best source.
	case errors.Is(err, errBadConfig):
		// Keep the corrupt file: it is the only copy of what the user had.
		corrupt := corruptName(path)
		if rerr := preserveFile(path, corrupt); rerr == nil {
			err = fmt.Errorf("%w (kept as %s)", err, filepath.Base(corrupt))
		} else if !os.IsNotExist(rerr) {
			err = fmt.Errorf("%w (keep unreadable file: %v)", err, rerr)
		}
	default:
		// An open/read failure (permissions, I/O, a directory) is not
		// corruption: leave the file alone and do not replace a newer config
		// with an older backup.
		*c = Config{}
		return false, err
	}

	backup, berr := loadConfigFile(filepath.Join(configDir, backupFile))
	if berr != nil {
		*c = Config{}
		return false, errors.Join(err, berr)
	}

	*c = *backup
	// write(false): never rotate the main into .bak here. It is either missing
	// or the corrupt file that could not be moved, and the good backup must
	// survive.
	if werr := c.write(false); werr != nil {
		return true, fmt.Errorf("%w; restored from %s but rewrite failed: %v", err, backupFile, werr)
	}
	return true, fmt.Errorf("%w; restored from %s", err, backupFile)
}

// corruptName returns an unused path for a preserved unreadable config.
func corruptName(path string) string {
	base := path + ".corrupt-" + configNow().UTC().Format("20060102T150405Z")
	name := base
	for i := 1; ; i++ {
		if _, err := os.Lstat(name); os.IsNotExist(err) {
			return name
		}
		name = fmt.Sprintf("%s-%d", base, i)
	}
}

// errBadConfig marks a decode failure, as opposed to an open/read failure.
var errBadConfig = errors.New("bad config")

// loadConfigFile decodes path into a fresh Config. Read failures are returned
// as they are; decode failures (including an empty file) carry errBadConfig.
func loadConfigFile(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	c := &Config{}
	if err := yaml.NewDecoder(bytes.NewReader(b)).Decode(c); err != nil {
		return nil, fmt.Errorf("%w: %v", errBadConfig, err)
	}
	return c, nil
}

// Write persists the configuration to disk. It is safe for concurrent use.
func (c *Config) Write() error {
	return c.write(true)
}

// write persists the configuration. rotate keeps the current file as .bak
// before publishing; only recovery passes false, because the main file there is
// unreadable and must not replace the good backup.
func (c *Config) write(rotate bool) error {
	writeMu.Lock()
	defer writeMu.Unlock()

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	defer enc.Close()

	enc.SetIndent(2)
	if err := enc.Encode(c); err != nil {
		return err
	}

	path := filepath.Join(configDir, configFile)
	// The config carries tunnel passwords: keep whatever mode the file already
	// has instead of widening it on every rewrite. When the main file is gone
	// (recovery), the backup is the file whose mode this one should keep.
	perm := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		perm = fi.Mode().Perm()
	} else if fi, err := os.Stat(filepath.Join(configDir, backupFile)); err == nil {
		perm = fi.Mode().Perm()
	}
	return writeFileAtomic(path, buf.Bytes(), perm, rotate)
}

// writeFileAtomic publishes data at path through a temp file in the same
// directory. A crash leaves either the old file or the new one, never an empty
// or half-written file.
func writeFileAtomic(path string, data []byte, perm os.FileMode, rotate bool) error {
	dir := filepath.Dir(path)

	f, err := os.CreateTemp(dir, ".wisper.yaml-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op after a successful rename; cleans up on failure

	if err := f.Chmod(perm); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	// Flush the data before publishing it: without this a crash can leave the
	// new name pointing at an empty inode.
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	return replaceFile(tmp, path, rotate)
}

// replaceFile keeps the current file as path+".bak" (when rotate is set) and
// publishes tmp at path. A crash between the two renames leaves the backup as
// the only file, which load restores on the next start.
func replaceFile(tmp, path string, rotate bool) error {
	if rotate {
		if _, err := os.Stat(path); err == nil {
			if err := renameFile(path, path+".bak"); err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}

	if err := renameFile(tmp, path); err != nil {
		return err
	}
	syncDir(filepath.Dir(path))
	return nil
}

// syncDir flushes the directory entry after a rename. It is best effort: some
// filesystems and platforms (notably Windows) cannot sync a directory, and the
// rename itself is already atomic on the ones that can.
func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}

// cloneTunnel deep-copies the slices a Tunnel owns that configuration readers
// may mutate after Get. RuleGroups owns its rule slices in addition to the
// outer list.
func cloneTunnel(t Tunnel) Tunnel {
	clone := t
	clone.Events = append([]event.Event(nil), t.Events...)
	clone.Rules = append([]string(nil), t.Rules...)
	if len(t.RuleGroups) > 0 {
		clone.RuleGroups = make([]RuleGroup, len(t.RuleGroups))
		for i, g := range t.RuleGroups {
			clone.RuleGroups[i] = RuleGroup{Name: g.Name, Rules: append([]string(nil), g.Rules...)}
		}
	}
	return clone
}

// deepCopyConfig returns a fully independent copy of the Config.
func deepCopyConfig(c *Config) *Config {
	cfg := &Config{}
	*cfg = *c

	if c.Settings != nil {
		cfg.Settings = &Settings{}
		*cfg.Settings = *c.Settings
	}

	if len(c.Tunnels) > 0 {
		cfg.Tunnels = make([]*Tunnel, len(c.Tunnels))
		for i, t := range c.Tunnels {
			if t != nil {
				clone := cloneTunnel(*t)
				cfg.Tunnels[i] = &clone
			}
		}
	}

	if len(c.EntryPoints) > 0 {
		cfg.EntryPoints = make([]*Tunnel, len(c.EntryPoints))
		for i, t := range c.EntryPoints {
			if t != nil {
				clone := cloneTunnel(*t)
				cfg.EntryPoints[i] = &clone
			}
		}
	}

	if len(c.Events) > 0 {
		cfg.Events = append([]event.Event(nil), c.Events...)
	}

	return cfg
}

// ServiceStats holds traffic statistics for a tunnel or entrypoint.
type ServiceStats struct {
	Time            time.Time
	TotalConns      uint64
	RequestRate     float64
	CurrentConns    uint64
	TotalErrs       uint64
	InputBytes      uint64
	InputRateBytes  uint64
	OutputBytes     uint64
	OutputRateBytes uint64
	// LanRouted, LanDenied and LanWithdrawn count a tun hub's peer-LAN
	// routing: the LANs routed for, the claims refused (never told to the
	// spoke), and the LANs withdrawn when their owner went quiet.
	LanRouted    uint64
	LanDenied    uint64
	LanWithdrawn uint64
}
