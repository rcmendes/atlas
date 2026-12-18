package cli

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// WorkspaceProfile is a Workspace profile a fixture's workspace.yaml lists; Name defaults to `default`.
type WorkspaceProfile struct {
	Name      string
	Core      []string // core Repository URLs, in order
	Knowledge []string // core URLs flagged `knowledge: true`
	Owners    []string
	Prefixes  []string
	// ExcludedOwners and ExcludedRepositories render the profile's `excluded` block.
	ExcludedOwners       []string
	ExcludedRepositories []string
}

// YAML renders the profile block; append settings such as enrichment or conventions after it.
func (p WorkspaceProfile) YAML() string { return profilesYAML(p) }

// profilesYAML renders a profiles block listing each profile in order.
func profilesYAML(ps ...WorkspaceProfile) string {
	var b strings.Builder
	b.WriteString("profiles:\n")
	for _, p := range ps {
		p.entry(&b)
	}
	return b.String()
}

func (p WorkspaceProfile) entry(b *strings.Builder) {
	if p.Name == "" {
		p.Name = "default"
	}
	b.WriteString("  - name: " + p.Name + "\n")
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
	writeList(b, "    owners", p.Owners)
	writeList(b, "    prefixes", p.Prefixes)
	if len(p.ExcludedOwners)+len(p.ExcludedRepositories) > 0 {
		b.WriteString("    excluded:\n")
		writeList(b, "      owners", p.ExcludedOwners)
		writeList(b, "      repositories", p.ExcludedRepositories)
	}
}

// writeList writes `key: ["a", "b"]`, or nothing when items is empty.
func writeList(b *strings.Builder, key string, items []string) {
	if len(items) == 0 {
		return
	}
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = fmt.Sprintf("%q", s)
	}
	b.WriteString(key + ": [" + strings.Join(quoted, ", ") + "]\n")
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
		{"two named profiles with exclusions", profilesYAML(
			WorkspaceProfile{Name: "main", Core: []string{"git@github.com:acme/api.git"}, ExcludedOwners: []string{"github.com/vendor"}},
			WorkspaceProfile{Name: "labs", Core: []string{"git@github.com:acme/lab.git"}, ExcludedRepositories: []string{"github.com/acme/*-fork"}},
		),
			"profiles:\n  - name: main\n    core:\n      - url: git@github.com:acme/api.git\n    excluded:\n      owners: [\"github.com/vendor\"]\n" +
				"  - name: labs\n    core:\n      - url: git@github.com:acme/lab.git\n    excluded:\n      repositories: [\"github.com/acme/*-fork\"]\n"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s:\ngot  %q\nwant %q", tc.name, tc.got, tc.want)
		}
	}
}
