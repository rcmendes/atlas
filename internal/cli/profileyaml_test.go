package cli

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// WorkspaceProfile is one Workspace profile a fixture's workspace.yaml lists, named `default` unless Name says.
type WorkspaceProfile struct {
	Name      string
	Core      []string // core Repository URLs, in order
	Knowledge []string // core URLs flagged `knowledge: true`
	Owners    []string
	Prefixes  []string
}

// YAML renders the profile block; append settings such as enrichment or conventions after it.
func (p WorkspaceProfile) YAML() string { return profilesYAML(p) }

// profilesYAML renders workspace.yaml's profiles block with each profile, in order.
func profilesYAML(ps ...WorkspaceProfile) string {
	var b strings.Builder
	b.WriteString("profiles:\n")
	for _, p := range ps {
		p.entry(&b)
	}
	return b.String()
}

func (p WorkspaceProfile) entry(b *strings.Builder) {
	b.WriteString("  - name: " + firstNonEmpty(p.Name, "default") + "\n")
	if len(p.Core) == 0 {
		b.WriteString("    core: []\n")
	} else {
		b.WriteString("    core:\n")
	}
	for _, url := range p.Core {
		b.WriteString("      - url: " + url + "\n")
		if slices.Contains(p.Knowledge, url) {
			b.WriteString("        knowledge: true\n")
		}
	}
	for _, list := range []struct {
		key   string
		items []string
	}{{"owners", p.Owners}, {"prefixes", p.Prefixes}} {
		if len(list.items) == 0 {
			continue
		}
		quoted := make([]string, len(list.items))
		for i, s := range list.items {
			quoted[i] = fmt.Sprintf("%q", s)
		}
		b.WriteString("    " + list.key + ": [" + strings.Join(quoted, ", ") + "]\n")
	}
}

// profileYAML renders a `default` profile listing these core URLs.
func profileYAML(core ...string) string { return WorkspaceProfile{Core: core}.YAML() }

// ProfileYAML and ProfilesYAML export profileYAML and profilesYAML to package cli_test.
var (
	ProfileYAML  = profileYAML
	ProfilesYAML = profilesYAML
)

func TestProfileYAMLRendersTheDefaultWorkspaceProfile(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  string
		want string
	}{
		{"no core", profileYAML(), "profiles:\n  - name: default\n    core: []\n"},
		{"core URLs", profileYAML("git@github.com:acme/orders.git", "https://github.com/acme/web.git"),
			"profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n      - url: https://github.com/acme/web.git\n"},
		{"knowledge, owners and prefixes", WorkspaceProfile{
			Core:      []string{"git@github.com:acme/api.git", "git@github.com:acme/hub.git"},
			Knowledge: []string{"git@github.com:acme/hub.git"},
			Owners:    []string{"github.com/acme"},
			Prefixes:  []string{"@acme/", "acme-"},
		}.YAML(),
			"profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/api.git\n      - url: git@github.com:acme/hub.git\n        knowledge: true\n" +
				"    owners: [\"github.com/acme\"]\n    prefixes: [\"@acme/\", \"acme-\"]\n"},
		{"two named profiles", profilesYAML(WorkspaceProfile{Name: "payments", Core: []string{"git@github.com:acme/api.git"}}, WorkspaceProfile{Name: "web"}),
			"profiles:\n  - name: payments\n    core:\n      - url: git@github.com:acme/api.git\n  - name: web\n    core: []\n"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s:\ngot  %q\nwant %q", tc.name, tc.got, tc.want)
		}
	}
}
