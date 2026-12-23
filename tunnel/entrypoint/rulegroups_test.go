package entrypoint

import (
	"bytes"
	"context"
	"os"
	"slices"
	"testing"

	cfg "github.com/go-gost/wisper/config"
	tp "github.com/go-gost/wisper/tunnel"
	"github.com/go-gost/x/registry"
)

func TestTungoRuleGroupsNormalizeLegacyRules(t *testing.T) {
	ep := NewTungoEntryPoint(
		tp.IDOption("tungo-groups-legacy"),
		tp.PeerOption(testPeerKey),
		tp.NetOption("10.10.100.250/32"),
		tp.RulesOption("example.com", "192.168.100.0/24"),
	)
	defer ep.Close()

	opts := ep.Options()
	if opts.ActiveRuleGroup != tp.DefaultRuleGroupName {
		t.Fatalf("active group = %q, want %q", opts.ActiveRuleGroup, tp.DefaultRuleGroupName)
	}
	if len(opts.RuleGroups) != 1 || opts.RuleGroups[0].Name != tp.DefaultRuleGroupName {
		t.Fatalf("rule groups = %+v, want one default group", opts.RuleGroups)
	}
	if !slices.Equal(opts.RuleGroups[0].Rules, []string{"example.com", "192.168.100.0/24"}) {
		t.Fatalf("default rules = %v, want legacy list", opts.RuleGroups[0].Rules)
	}
	if !slices.Equal(opts.Rules, opts.RuleGroups[0].Rules) {
		t.Fatalf("legacy Rules = %v, want active group rules %v", opts.Rules, opts.RuleGroups[0].Rules)
	}
}

func TestTungoRuleGroupsLiveSwitchAndEdit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{})

	const id = "tungo-groups-live"
	const rulesName = "tungo-rules-" + id
	tungoCleanup(t, id)

	ep := NewTungoEntryPoint(
		tp.IDOption(id),
		tp.PeerOption(testPeerKey),
		tp.NetOption("10.10.100.250/32"),
		tp.RuleGroupsOption([]tp.RuleGroup{
			{Name: "home", Rules: []string{"home.example"}},
			{Name: "work", Rules: []string{"work.example", "10.20.0.0/16"}},
		}, "home"),
	)
	s := ep.(*tungoEntryPoint)
	if err := s.init(); err != nil {
		t.Fatalf("init: %v", err)
	}

	ctx := context.Background()
	listed := func(addr string) bool {
		bp := registry.BypassRegistry().GetAll()[rulesName]
		if bp == nil {
			t.Fatalf("%s is not registered", rulesName)
		}
		// Whitelist bypass: Contains is false for listed destinations.
		return !bp.Contains(ctx, "tcp", addr)
	}
	if !listed("home.example:443") || listed("work.example:443") {
		t.Fatal("initial active group is not home")
	}

	if !s.SetActiveRuleGroup("work") {
		t.Fatal("SetActiveRuleGroup(work) = false, want true")
	}
	opts := ep.Options()
	if opts.ActiveRuleGroup != "work" {
		t.Fatalf("active group = %q, want work", opts.ActiveRuleGroup)
	}
	if !slices.Equal(opts.Rules, []string{"work.example", "10.20.0.0/16"}) {
		t.Fatalf("active rules = %v, want work group", opts.Rules)
	}
	if !listed("work.example:443") || listed("home.example:443") || !listed("10.20.1.2:80") {
		t.Fatal("live bypass did not switch to work group")
	}
	if len(s.config.Bypasses) != 1 || !slices.Equal(s.config.Bypasses[0].Matchers, []string{"work.example", "10.20.0.0/16"}) {
		t.Fatalf("config bypass matchers = %+v, want work rules", s.config.Bypasses)
	}

	if s.SetActiveRuleGroup("missing") {
		t.Fatal("SetActiveRuleGroup(missing) = true, want false")
	}
	if got := ep.Options().ActiveRuleGroup; got != "work" {
		t.Fatalf("active group after unknown switch = %q, want work", got)
	}

	// Editing through the legacy rules setter changes only the active group.
	s.SetRules([]string{"work2.example"})
	opts = ep.Options()
	if len(opts.RuleGroups) != 2 {
		t.Fatalf("rule groups after rules edit = %+v, want both groups", opts.RuleGroups)
	}
	if !slices.Equal(opts.RuleGroups[0].Rules, []string{"home.example"}) {
		t.Fatalf("inactive group rules = %v, want home.example", opts.RuleGroups[0].Rules)
	}
	if !slices.Equal(opts.RuleGroups[1].Rules, []string{"work2.example"}) {
		t.Fatalf("active group rules = %v, want work2.example", opts.RuleGroups[1].Rules)
	}
	if !listed("work2.example:443") || listed("work.example:443") {
		t.Fatal("live bypass did not update the active group's rules")
	}

	s.SetRuleGroups([]tp.RuleGroup{
		{Name: "one", Rules: []string{"one.example"}},
		{Name: "two", Rules: nil},
	}, "two")
	opts = ep.Options()
	if opts.ActiveRuleGroup != "two" || len(opts.Rules) != 0 || len(opts.RuleGroups) != 2 {
		t.Fatalf("after SetRuleGroups: active=%q rules=%v groups=%+v", opts.ActiveRuleGroup, opts.Rules, opts.RuleGroups)
	}
	if listed("one.example:443") || listed("anything.example:443") {
		t.Fatal("empty active group still tunnels a destination")
	}
	_ = ep.Close()
}

func TestTungoRuleGroupsRoundTrip(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Set(&cfg.Config{})

	const id = "tungo-groups-roundtrip"
	tungoCleanup(t, id)
	for i := Count() - 1; i >= 0; i-- {
		Delete(GetIndex(i).ID())
	}
	t.Cleanup(func() {
		for i := Count() - 1; i >= 0; i-- {
			Delete(GetIndex(i).ID())
		}
	})

	groups := []tp.RuleGroup{
		{Name: "home", Rules: []string{"example.com", "home.pi"}},
		{Name: "work", Rules: []string{"work.example", "10.0.0.0/8"}},
	}
	ep := NewTungoEntryPoint(
		tp.IDOption(id),
		tp.PeerOption(testPeerKey),
		tp.NetOption("10.10.100.250/32"),
		tp.RuleGroupsOption(groups, "work"),
	)
	Add(ep)
	if err := ep.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := SaveConfig(); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	saved := cfg.Get().EntryPoints
	if len(saved) != 1 {
		t.Fatalf("saved %d entrypoints, want 1", len(saved))
	}
	if len(saved[0].RuleGroups) != 2 || saved[0].ActiveRuleGroup != "work" {
		t.Fatalf("saved groups=%+v active=%q, want both and work", saved[0].RuleGroups, saved[0].ActiveRuleGroup)
	}
	if !slices.Equal(saved[0].Rules, []string{"work.example", "10.0.0.0/8"}) {
		t.Fatalf("saved legacy rules = %v, want active group rules", saved[0].Rules)
	}
	raw, err := os.ReadFile("wisper.yaml")
	if err != nil {
		t.Fatalf("read back config: %v", err)
	}
	for _, key := range []string{"rule_groups:", "active_rule_group: work"} {
		if !bytes.Contains(raw, []byte(key)) {
			t.Errorf("wisper.yaml missing %q:\n%s", key, raw)
		}
	}

	Delete(id)
	LoadConfig()
	loaded := Get(id)
	if loaded == nil {
		t.Fatal("LoadConfig restored no entrypoint")
	}
	opts := loaded.Options()
	if opts.ActiveRuleGroup != "work" || len(opts.RuleGroups) != 2 {
		t.Fatalf("loaded active=%q groups=%+v, want work and both groups", opts.ActiveRuleGroup, opts.RuleGroups)
	}
	if !slices.Equal(opts.Rules, []string{"work.example", "10.0.0.0/8"}) {
		t.Fatalf("loaded active rules = %v, want work rules", opts.Rules)
	}
	if !slices.Equal(opts.RuleGroups[0].Rules, []string{"example.com", "home.pi"}) {
		t.Fatalf("loaded home rules = %v, want original", opts.RuleGroups[0].Rules)
	}
	// A replacement built from TunnelOptions carries the groups too.
	next := NewTungoEntryPoint(tp.TunnelOptions(opts)...)
	if got := next.Options(); got.ActiveRuleGroup != "work" || len(got.RuleGroups) != 2 {
		t.Fatalf("TunnelOptions lost groups: active=%q groups=%+v", got.ActiveRuleGroup, got.RuleGroups)
	}
	_ = next.Close()
}
