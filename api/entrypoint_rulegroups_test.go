package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/go-gost/wisper/tunnel"
	"github.com/go-gost/wisper/tunnel/entrypoint"
	xconfig "github.com/go-gost/x/config"
	"github.com/go-gost/x/registry"
)

func responseRuleGroups(t *testing.T, body map[string]any) []ruleGroupJSON {
	t.Helper()
	opts, ok := body["options"].(map[string]any)
	if !ok {
		t.Fatalf("response has no options object: %v", body)
	}
	raw, _ := opts["rule_groups"].([]any)
	b, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal rule_groups: %v", err)
	}
	var groups []ruleGroupJSON
	if err := json.Unmarshal(b, &groups); err != nil {
		t.Fatalf("decode rule_groups: %v", err)
	}
	return groups
}

func responseActiveRuleGroup(t *testing.T, body map[string]any) string {
	t.Helper()
	opts, ok := body["options"].(map[string]any)
	if !ok {
		t.Fatalf("response has no options object: %v", body)
	}
	name, _ := opts["active_rule_group"].(string)
	return name
}

func TestValidateRuleGroupsRequest(t *testing.T) {
	tests := []struct {
		name    string
		req     *entrypointCreateRequest
		wantErr string
	}{
		{
			name: "duplicate group names",
			req: func() *entrypointCreateRequest {
				r := validDirectTungo()
				groups := []ruleGroupJSON{{Name: "home"}, {Name: " home "}}
				r.RuleGroups = &groups
				return r
			}(),
			wantErr: `duplicate rule group name "home"`,
		},
		{
			name: "blank group name",
			req: func() *entrypointCreateRequest {
				r := validDirectTungo()
				groups := []ruleGroupJSON{{Name: "  "}}
				r.RuleGroups = &groups
				return r
			}(),
			wantErr: "rule_groups[0].name is required",
		},
		{
			name: "empty group list",
			req: func() *entrypointCreateRequest {
				r := validDirectTungo()
				groups := []ruleGroupJSON{}
				r.RuleGroups = &groups
				return r
			}(),
			wantErr: "rule_groups must contain at least one group",
		},
		{
			name: "unknown active group",
			req: func() *entrypointCreateRequest {
				r := validDirectTungo()
				groups := []ruleGroupJSON{{Name: "home"}}
				active := "work"
				r.RuleGroups = &groups
				r.ActiveRuleGroup = &active
				return r
			}(),
			wantErr: `active_rule_group "work" is not in rule_groups`,
		},
		{
			name: "active group without groups",
			req: func() *entrypointCreateRequest {
				r := validDirectTungo()
				active := "work"
				r.ActiveRuleGroup = &active
				return r
			}(),
			wantErr: "active_rule_group requires rule_groups",
		},
		{
			name: "legacy rules disagree with active group",
			req: func() *entrypointCreateRequest {
				r := validDirectTungo()
				groups := []ruleGroupJSON{{Name: "home", Rules: []string{"example.com"}}}
				rules := []string{"other.example"}
				r.RuleGroups = &groups
				r.Rules = &rules
				return r
			}(),
			wantErr: "rules and rule_groups disagree",
		},
		{
			name: "rule groups on a non-tungo entrypoint",
			req: func() *entrypointCreateRequest {
				r := validDirectTungo()
				r.Type = entrypoint.TunEntryPoint
				groups := []ruleGroupJSON{{Name: "home"}}
				r.RuleGroups = &groups
				return r
			}(),
			wantErr: "rule_groups applies to tungo entrypoints",
		},
		{
			name: "active group on a non-tungo entrypoint",
			req: func() *entrypointCreateRequest {
				r := validDirectTungo()
				r.Type = entrypoint.TunEntryPoint
				active := "home"
				r.ActiveRuleGroup = &active
				return r
			}(),
			wantErr: "active_rule_group applies to tungo entrypoints",
		},
		{
			name: "valid groups with trimmed names",
			req: func() *entrypointCreateRequest {
				r := validDirectTungo()
				groups := []ruleGroupJSON{
					{Name: " home ", Rules: []string{"example.com"}},
					{Name: "work", Rules: nil},
				}
				active := "work"
				r.RuleGroups = &groups
				r.ActiveRuleGroup = &active
				return r
			}(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateEntryPointRequest(tt.req.Type, tt.req)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("validate = %v, want nil", err)
				}
				if got := (*tt.req.RuleGroups)[0].Name; got != "home" {
					t.Errorf("trimmed name = %q, want home", got)
				}
				return
			}
			if err == nil || err.Error() != tt.wantErr {
				t.Fatalf("validate = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestEntrypointRuleGroupsCreateRoundTrip(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	useGostLogger(t)

	const id = "ep-tungo-groups-create"
	const peer = "dlDU8quxCanhD3AUC--KX3F1jhYoc-OjICF-Lez8FhA"
	resp, created := postJSON(t, srv.URL+"/api/entrypoints", map[string]any{
		"id": id, "type": "tungo", "name": "phone", "net": "10.20.0.250/32",
		"peer": peer, "routes": "0.0.0.0/0", "device_name": refusedDeviceName,
		"rule_groups": []map[string]any{
			{"name": "home", "rules": []string{"home.example"}},
			{"name": " work ", "rules": []string{"work.example", "10.0.0.0/8"}},
		},
		"active_rule_group": "work",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create with groups = %d: %v, want 201", resp.StatusCode, created)
	}
	defer entrypoint.Delete(id)
	requireStartRefused(t, id)

	groups := responseRuleGroups(t, created)
	if len(groups) != 2 {
		t.Fatalf("response rule_groups = %+v, want 2", groups)
	}
	if groups[0].Name != "home" || !slices.Equal(groups[0].Rules, []string{"home.example"}) {
		t.Errorf("group 0 = %+v, want home", groups[0])
	}
	if groups[1].Name != "work" || !slices.Equal(groups[1].Rules, []string{"work.example", "10.0.0.0/8"}) {
		t.Errorf("group 1 = %+v, want trimmed work", groups[1])
	}
	if got := responseActiveRuleGroup(t, created); got != "work" {
		t.Errorf("active_rule_group = %q, want work", got)
	}
	if got := entrypointRules(t, created); !slices.Equal(got, []string{"work.example", "10.0.0.0/8"}) {
		t.Errorf("legacy rules = %v, want active group rules", got)
	}
	ep := entrypoint.Get(id)
	if ep == nil {
		t.Fatal("created entrypoint is not registered")
	}
	opts := ep.Options()
	if len(opts.RuleGroups) != 2 || opts.ActiveRuleGroup != "work" {
		t.Errorf("stored groups=%+v active=%q", opts.RuleGroups, opts.ActiveRuleGroup)
	}
}

func TestEntrypointRuleGroupsSwitchAndUpdateInPlace(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	useGostLogger(t)
	t.Chdir(t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	const id = "ep-tungo-groups-live"
	const peer = "dlDU8quxCanhD3AUC--KX3F1jhYoc-OjICF-Lez8FhA"
	const rulesName = "tungo-rules-" + id

	ep := entrypoint.NewTungoEntryPoint(
		tunnel.IDOption(id),
		tunnel.NameOption("phone"),
		tunnel.NetOption("10.20.0.250/32"),
		tunnel.PeerOption(peer),
		tunnel.RoutesOption("0.0.0.0/0"),
		tunnel.DNSOption("192.168.100.100"),
		tunnel.RuleGroupsOption([]tunnel.RuleGroup{
			{Name: "home", Rules: []string{"home.example"}},
			{Name: "work", Rules: []string{"work.example"}},
		}, "home"),
	)
	if _, err := ep.(interface {
		ChainConfig() (*xconfig.ChainConfig, error)
	}).ChainConfig(); err != nil {
		t.Fatalf("assemble chain: %v", err)
	}
	entrypoint.Add(ep)
	t.Cleanup(func() { entrypoint.Delete(id) })

	listed := func(addr string) bool {
		bp := registry.BypassRegistry().GetAll()[rulesName]
		if bp == nil {
			t.Fatalf("%s is not registered", rulesName)
		}
		return !bp.Contains(context.Background(), "tcp", addr)
	}
	if !listed("home.example:443") || listed("work.example:443") {
		t.Fatal("initial home group is not active")
	}

	resp, body := putJSON(t, srv.URL+"/api/entrypoints/"+id+"/rule-groups/active", map[string]any{
		"name": " work ",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("switch active group = %d: %v, want 200", resp.StatusCode, body)
	}
	if got := responseActiveRuleGroup(t, body); got != "work" {
		t.Errorf("response active group = %q, want work", got)
	}
	if got := entrypointRules(t, body); !slices.Equal(got, []string{"work.example"}) {
		t.Errorf("response rules = %v, want work rules", got)
	}
	if got := entrypoint.Get(id); got != ep {
		t.Fatal("switching groups replaced the entrypoint")
	}
	if !listed("work.example:443") || listed("home.example:443") {
		t.Fatal("switch did not reach the live bypass")
	}

	resp, body = putJSON(t, srv.URL+"/api/entrypoints/"+id+"/rule-groups/active", map[string]any{
		"name": "missing",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("switch to missing group = %d: %v, want 400", resp.StatusCode, body)
	}
	if got := ep.Options().ActiveRuleGroup; got != "work" {
		t.Errorf("active group after refused switch = %q, want work", got)
	}

	resp, body = putJSON(t, srv.URL+"/api/entrypoints/"+id+"/rule-groups/active", map[string]any{})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("switch without name = %d: %v, want 400", resp.StatusCode, body)
	}

	// A full PUT that only changes the groups edits in place as well.
	resp, body = putJSON(t, srv.URL+"/api/entrypoints/"+id, map[string]any{
		"type": "tungo", "name": "phone", "net": "10.20.0.250/32", "peer": peer,
		"routes": "0.0.0.0/0",
		"rule_groups": []map[string]any{
			{"name": "home", "rules": []string{"home2.example"}},
			{"name": "work", "rules": []string{"work2.example", "10.30.0.0/16"}},
		},
		"active_rule_group": "home",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update groups = %d: %v, want 200", resp.StatusCode, body)
	}
	if got := entrypoint.Get(id); got != ep {
		t.Fatal("group edit rebuilt the entrypoint")
	}
	if got := responseActiveRuleGroup(t, body); got != "home" {
		t.Errorf("response active group after PUT = %q, want home", got)
	}
	if !listed("home2.example:443") || listed("home.example:443") || listed("work2.example:443") {
		t.Fatal("group edit did not reach the live bypass")
	}

	// The legacy rules endpoint edits the active group only.
	resp, body = putJSON(t, srv.URL+"/api/entrypoints/"+id+"/rules", map[string]any{
		"rules": []string{"legacy.example"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy rules update = %d: %v, want 200", resp.StatusCode, body)
	}
	groups := responseRuleGroups(t, body)
	if len(groups) != 2 || !slices.Equal(groups[0].Rules, []string{"legacy.example"}) ||
		!slices.Equal(groups[1].Rules, []string{"work2.example", "10.30.0.0/16"}) {
		t.Fatalf("groups after legacy rules edit = %+v, want active updated and work preserved", groups)
	}
	if !listed("legacy.example:443") || listed("home2.example:443") {
		t.Fatal("legacy rules edit did not reach the active group")
	}
}
