package mapwriter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/apoema/atlas/internal/core"
	"github.com/apoema/atlas/internal/domain"
)

type Repository struct {
	Name          domain.RepositoryName `json:"name"`
	DefaultBranch string                `json:"defaultBranch"`
	SHA           string                `json:"sha"`
	Knowledge     bool                  `json:"knowledge,omitempty"`
	// Docs are the Repository's own AGENTS.md and README files at its root, linked from its page.
	Docs []string `json:"docs,omitempty"`
	// Glossary holds the terms of a Knowledge repository, so Enrichment can use the Workspace's vocabulary.
	Glossary []domain.GlossaryTerm `json:"glossary,omitempty"`
}

// Glossary returns every term of the Map's Knowledge Repositories, so Enrichment can use the Workspace's vocabulary.
func (m Map) Glossary() []domain.GlossaryTerm {
	terms := []domain.GlossaryTerm{}
	for _, r := range m.Repositories {
		terms = append(terms, r.Glossary...)
	}
	return terms
}

// History says where Requirement history came from and whether it is partial; nil when no ID pattern is configured.
type History struct {
	Source  domain.RequirementSource `json:"source"`
	Partial bool                     `json:"partial"`
}

// UnitFile is the page name of a Unit: its key with / replaced by __.
func UnitFile(k domain.UnitKey) string { return strings.ReplaceAll(string(k), "/", "__") + ".md" }

// Write puts map.json, INDEX.md and units/<unit>.md into dir. Output is deterministic (no timestamps).
func Write(dir string, repos []Repository, units []core.MapUnit, hist *History) error {
	if err := os.MkdirAll(filepath.Join(dir, "units"), 0o755); err != nil {
		return err
	}
	if repos == nil {
		repos = []Repository{}
	}
	if units == nil {
		units = []core.MapUnit{}
	}
	js, err := json.MarshalIndent(map[string]any{"repositories": repos, "units": units, "requirementHistory": hist}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "map.json"), append(js, '\n'), 0o644); err != nil {
		return err
	}
	var idx strings.Builder
	idx.WriteString("# Map index\n\n")
	for _, u := range units {
		fmt.Fprintf(&idx, "- [%s](units/%s) (%s) - %s", u.DisplayName, UnitFile(u.Key), u.Kind, u.Repository)
		if u.Profile != nil && u.Profile.Stale {
			idx.WriteString(" - **stale unit profile**")
		}
		idx.WriteString("\n")
		for _, c := range u.Components {
			fmt.Fprintf(&idx, "  - %s (`%s`)\n", c.DisplayName, c.Key)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "INDEX.md"), []byte(idx.String()), 0o644); err != nil {
		return err
	}
	for _, u := range units {
		var b strings.Builder
		fmt.Fprintf(&b, "# %s\n\n- Key: `%s`\n- Kind: %s\n- Repository: %s\n", u.DisplayName, u.Key, u.Kind, u.Repository)
		if u.Owner != "" {
			fmt.Fprintf(&b, "- Owner: %s\n", u.Owner)
		}
		if len(u.Domains) > 0 {
			fmt.Fprintf(&b, "- Domains: %s\n", strings.Join(u.Domains, ", "))
		}
		for _, a := range u.Aliases {
			fmt.Fprintf(&b, "- Alias: `%s`\n", a)
		}
		if len(u.Conflicts) > 0 {
			b.WriteString("\n## Conflicts\n\n")
			for _, c := range u.Conflicts {
				fmt.Fprintf(&b, "- **%s** is disputed, showing `%s`; fix it with a Descriptor:\n", c.Field, c.Chosen)
				for _, cl := range c.Claims {
					fmt.Fprintf(&b, "  - `%s` per %s (%s)\n", cl.Value, cl.Extractor, cl.Location)
				}
			}
		}
		writeProfile(&b, u)
		b.WriteString("\n## Facts\n\n")
		for _, f := range u.Facts {
			what := "unit `" + f.DisplayName + "`"
			if f.DisplayName == "" {
				what = "owner `" + f.Owner + "`"
			}
			fmt.Fprintf(&b, "- %s: %s from %s (%s) at %s@%s\n", f.Provenance, what, f.Source.Extractor, f.Source.Location, f.Source.Repository, f.Source.SHA)
		}
		section := func(title string, n int, line func(i int) string) {
			if n == 0 {
				return
			}
			fmt.Fprintf(&b, "\n## %s\n\n", title)
			for i := 0; i < n; i++ {
				b.WriteString("- " + line(i) + "\n")
			}
		}
		section("Components", len(u.Components), func(i int) string {
			c := u.Components[i]
			return fmt.Sprintf("`%s` (%s)%s%s", c.Key, c.DisplayName, aliasList(c.Aliases), reqList(c.Requirements))
		})
		section("Interfaces", len(u.Interfaces), func(i int) string {
			return fmt.Sprintf("%s %s (%s)", u.Interfaces[i].Kind, u.Interfaces[i].Name, u.Interfaces[i].Source.Location)
		})
		section("Entry points", len(u.EntryPoints), func(i int) string {
			e := u.EntryPoints[i]
			s := fmt.Sprintf("%s `%s`", e.Kind, e.Name)
			if e.Component != "" {
				s = fmt.Sprintf("`%s` %s", e.Component, s)
			}
			return s + fmt.Sprintf(" (%s)", e.Source.Location)
		})
		section("Calls", len(u.Calls), func(i int) string {
			return fmt.Sprintf("`%s` via `%s` (%s)", u.Calls[i].To, u.Calls[i].Via, u.Calls[i].Provenance)
		})
		section("Pinned contracts", len(u.PinnedContracts), func(i int) string {
			pc := u.PinnedContracts[i]
			s := fmt.Sprintf("`%s` %s pin `%s`", pc.Provider, pc.Asset, pc.Pin)
			if pc.To != "" {
				s += fmt.Sprintf(" -> `%s` %s", pc.To, pc.Interface)
			}
			return s
		})
		if hist != nil {
			section("Requirement history", len(u.Requirements), func(i int) string {
				return reqList(u.Requirements[i : i+1])[2:]
			})
		}
		section("Depends on", len(u.DependsOn), func(i int) string {
			return fmt.Sprintf("`%s` pin `%s`", u.DependsOn[i].To, u.DependsOn[i].Pin)
		})
		section("External libraries", len(u.ExternalLibraries), func(i int) string {
			return fmt.Sprintf("%s `%s`", u.ExternalLibraries[i].Name, u.ExternalLibraries[i].Pin)
		})
		section("Unresolved uses", len(u.UnresolvedUses), func(i int) string {
			return fmt.Sprintf("%s `%s`", u.UnresolvedUses[i].Name, u.UnresolvedUses[i].Pin)
		})
		section("Infrastructure uses", len(u.InfraUses), func(i int) string {
			return u.InfraUses[i]
		})
		section("Deployments", len(u.Deployments), func(i int) string {
			d := u.Deployments[i]
			return fmt.Sprintf("%s (%s at %s in %s@%s)", d.Tool, d.Source.Extractor, d.Source.Location, d.Source.Repository, d.Source.SHA)
		})
		section("External systems", len(u.ExternalSystems), func(i int) string {
			return u.ExternalSystems[i]
		})
		if err := os.WriteFile(filepath.Join(dir, "units", UnitFile(u.Key)), []byte(b.String()), 0o644); err != nil {
			return err
		}
	}
	return writeLayout(dir, repos, units)
}

func aliasList(as []domain.ComponentKey) string {
	var parts []string
	for _, a := range as {
		parts = append(parts, "`"+string(a)+"`")
	}
	if len(parts) == 0 {
		return ""
	}
	return " (alias " + strings.Join(parts, ", ") + ")"
}

func reqList(rs []domain.RequirementEntry) string {
	var parts []string
	for _, r := range rs {
		refs := strings.Join(r.Commits, ", ")
		for _, n := range r.PullRequests {
			refs = fmt.Sprintf("#%d ", n) + refs
		}
		parts = append(parts, fmt.Sprintf("%s (%s %s)", r.ID, r.Source, refs))
	}
	if len(parts) == 0 {
		return ""
	}
	return ": " + strings.Join(parts, "; ")
}

func writeProfile(b *strings.Builder, u core.MapUnit) {
	p := u.Profile
	if p == nil {
		return
	}
	b.WriteString("\n## Unit profile\n\n")
	if p.Stale {
		b.WriteString("**Stale unit profile**: the Unit's Extracted facts changed since it was written; rewrite it with `atlas enrich`.\n\n")
	}
	fmt.Fprintf(b, "%s\n\n- Written by: %s\n- Owning team: %s\n- Stack: %s\n", p.Purpose, p.Provenance, p.OwningTeam, strings.Join(p.Stack, ", "))
	for _, l := range []struct {
		title string
		items []string
	}{{"Capabilities", p.Capabilities}, {"Concepts", p.Concepts}} {
		if len(l.items) > 0 {
			fmt.Fprintf(b, "\n### %s\n\n- %s\n", l.title, strings.Join(l.items, "\n- "))
		}
	}
	for _, c := range u.Components {
		if s, ok := p.Components[c.Key]; ok {
			fmt.Fprintf(b, "\n### Component %s\n\n%s\n", c.DisplayName, s)
		}
	}
}
