package tunnel

import (
	"fmt"
	"slices"
	"strings"

	"github.com/go-gost/wisper/config"
)

// DefaultRuleGroupName names the single group a split has when no named
// groups are configured. A config that predates rule groups (or an API client
// that still sends the legacy rules list) reads back as this group.
const DefaultRuleGroupName = "default"

// RuleGroup is one named set of split rules. A tungo entrypoint can keep
// several groups but routes through exactly one at a time; switching groups
// replaces the active rule list in place without rebuilding the device.
type RuleGroup struct {
	Name  string
	Rules []string
}

// CloneRuleGroups returns a deep copy of groups, preserving nil versus empty
// rule slices only as far as the caller's backing arrays are concerned: every
// returned group owns its rules slice.
func CloneRuleGroups(groups []RuleGroup) []RuleGroup {
	if groups == nil {
		return nil
	}
	out := make([]RuleGroup, len(groups))
	for i, g := range groups {
		out[i] = RuleGroup{Name: g.Name, Rules: slices.Clone(g.Rules)}
	}
	return out
}

// NormalizeRuleGroups reconciles the group list, the active group name and the
// legacy single rules list into the canonical in-memory form: at least one
// group with a non-empty unique name, an active name that exists, and the
// active group's rules as the third return value. Groups win over legacyRules
// when both are supplied; legacyRules is used only when no groups exist.
func NormalizeRuleGroups(groups []RuleGroup, active string, legacyRules []string) ([]RuleGroup, string, []string) {
	active = strings.TrimSpace(active)
	if len(groups) == 0 {
		name := active
		if name == "" {
			name = DefaultRuleGroupName
		}
		rules := slices.Clone(legacyRules)
		return []RuleGroup{{Name: name, Rules: rules}}, name, slices.Clone(rules)
	}

	out := make([]RuleGroup, 0, len(groups))
	used := make(map[string]bool, len(groups))
	for i, g := range groups {
		name := strings.TrimSpace(g.Name)
		if name == "" {
			name = DefaultRuleGroupName
			if i > 0 {
				name = fmt.Sprintf("%s-%d", DefaultRuleGroupName, i+1)
			}
		}
		base := name
		for n := 2; used[name]; n++ {
			name = fmt.Sprintf("%s-%d", base, n)
		}
		used[name] = true
		out = append(out, RuleGroup{Name: name, Rules: slices.Clone(g.Rules)})
	}

	if active == "" || !used[active] {
		active = out[0].Name
	}
	for _, g := range out {
		if g.Name == active {
			return out, active, slices.Clone(g.Rules)
		}
	}
	return out, out[0].Name, slices.Clone(out[0].Rules)
}

// RuleGroupsFromConfig converts persisted rule groups to runtime ones.
func RuleGroupsFromConfig(groups []config.RuleGroup) []RuleGroup {
	if len(groups) == 0 {
		return nil
	}
	out := make([]RuleGroup, len(groups))
	for i, g := range groups {
		out[i] = RuleGroup{Name: g.Name, Rules: slices.Clone(g.Rules)}
	}
	return out
}

// RuleGroupsToConfig converts runtime rule groups to their persisted shape.
func RuleGroupsToConfig(groups []RuleGroup) []config.RuleGroup {
	if len(groups) == 0 {
		return nil
	}
	out := make([]config.RuleGroup, len(groups))
	for i, g := range groups {
		out[i] = config.RuleGroup{Name: g.Name, Rules: slices.Clone(g.Rules)}
	}
	return out
}
