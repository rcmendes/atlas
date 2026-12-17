package mapwriter

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

// Map types shared with the scan use case; defined in core.
type (
	Repository = core.Repository
	History    = core.History
)

// Glossary returns every term of the Map's Knowledge Repositories, so Enrichment can use the Workspace's vocabulary.
func (m Map) Glossary() []domain.GlossaryTerm {
	terms := []domain.GlossaryTerm{}
	for _, r := range m.Repositories {
		terms = append(terms, r.Glossary...)
	}
	return terms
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
	ext := externalSystems(units)
	js, err := json.MarshalIndent(map[string]any{"repositories": repos, "units": units, "requirementHistory": hist, "externalSystems": ext}, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(dir, "map.json"), append(js, '\n')); err != nil {
		return err
	}
	var idx strings.Builder
	idx.WriteString("# Map index\n\n")
	for _, u := range units {
		// One line per Unit: name, kind, Domain, Repository, Capabilities; Components stay inline below it.
		fmt.Fprintf(&idx, "- [%s](units/%s) (%s) - Domain: %s - Repository: %s - Capabilities: %s",
			u.DisplayName, UnitFile(u.Key), u.Kind, joinOrDash(indexDomains(u)), u.Repository, capabilities(u))
		if u.Profile != nil && u.Profile.Stale {
			idx.WriteString(" - **stale unit profile**")
		}
		idx.WriteString("\n")
		for _, c := range u.Components {
			fmt.Fprintf(&idx, "  - %s (`%s`)\n", c.DisplayName, c.Key)
		}
	}
	if len(ext) > 0 {
		idx.WriteString("\n## External systems\n\n")
		for _, e := range ext {
			fmt.Fprintf(&idx, "- %s: used by %s\n", e.Name, keyList(e.Units))
		}
	}
	if err := writeFileAtomic(filepath.Join(dir, "INDEX.md"), []byte(idx.String())); err != nil {
		return err
	}
	for _, u := range units {
		var b strings.Builder
		writeFrontmatter(&b, u)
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
			fmt.Fprintf(&b, "- %s: %s from %s (%s) at %s@%s\n", f.Provenance, factDescription(f), f.Source.Extractor, f.Source.Location, f.Source.Repository, f.Source.SHA)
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
		section("Interfaces provided", len(u.Interfaces), func(i int) string {
			in := u.Interfaces[i]
			return fmt.Sprintf("%s %s (%s)", in.Kind, in.Name, in.Source.Location)
		})
		// Interfaces used: the HTTP Interfaces and pinned contracts this Unit calls, with how each use was recognised.
		if n := len(u.Calls) + len(u.PinnedContracts) + len(u.UsedInterfaces); n > 0 {
			b.WriteString("\n## Interfaces used\n\n")
			for _, c := range u.Calls {
				if c.Interface != "" {
					fmt.Fprintf(&b, "- `%s` GraphQL `%s` (%s)\n", c.To, c.Interface, c.Provenance)
					continue
				}
				fmt.Fprintf(&b, "- `%s` via `%s` (%s)\n", c.To, c.Via, c.Provenance)
			}
			for _, pc := range u.PinnedContracts {
				s := fmt.Sprintf("`%s` `%s` pin `%s`", pc.Provider, pc.Asset, pc.Pin)
				if pc.To != "" {
					s += fmt.Sprintf(" -> `%s` `%s`", pc.To, pc.Interface)
				}
				b.WriteString("- " + s + "\n")
			}
			for _, in := range u.UsedInterfaces {
				s := fmt.Sprintf("%s `%s` (%s)", in.Kind, in.Name, in.Provenance)
				if in.Direction != "" {
					s += " - " + string(in.Direction)
				}
				if len(in.Topics) > 0 {
					s += " - Topics: " + strings.Join(in.Topics, ", ")
				}
				b.WriteString("- " + s + "\n")
			}
		}
		writeEntryPoints(&b, u.EntryPoints)
		if len(u.Requirements) > 0 {
			b.WriteString("\n## Requirement history\n\n")
			if hist != nil && hist.Partial {
				b.WriteString("_Partial history: some Repositories had no pull request access (commit messages only) or pull requests with too many files to attribute fully._\n\n")
			}
			for i := range u.Requirements {
				b.WriteString("- " + reqList(u.Requirements[i : i+1])[2:] + "\n")
			}
		}
		section("Depends on", len(u.DependsOn), func(i int) string {
			return fmt.Sprintf("`%s` pin `%s`%s", u.DependsOn[i].To, u.DependsOn[i].Pin, unresolvedNote(u.DependsOn[i].PinUnresolved))
		})
		section("Bundles", len(u.Bundles), func(i int) string {
			return fmt.Sprintf("`%s`", u.Bundles[i].To)
		})
		section("External libraries", len(u.ExternalLibraries), func(i int) string {
			return fmt.Sprintf("%s `%s`%s", u.ExternalLibraries[i].Name, u.ExternalLibraries[i].Pin, unresolvedNote(u.ExternalLibraries[i].PinUnresolved))
		})
		section("Unresolved uses", len(u.UnresolvedUses), func(i int) string {
			if u.UnresolvedUses[i].Kind == core.MessageTypeKind {
				return u.UnresolvedUses[i].Name + " (message type payload)"
			}
			if u.UnresolvedUses[i].Kind == core.GraphQLSchemaKind {
				return u.UnresolvedUses[i].Name + " (GraphQL schema)"
			}
			return fmt.Sprintf("%s `%s`%s", u.UnresolvedUses[i].Name, u.UnresolvedUses[i].Pin, unresolvedNote(u.UnresolvedUses[i].PinUnresolved))
		})
		section("Infrastructure uses", len(u.InfraUses), func(i int) string {
			return u.InfraUses[i]
		})
		section("Deployments", len(u.Deployments), func(i int) string {
			d := u.Deployments[i]
			s := fmt.Sprintf("%s (%s at %s in %s@%s)", d.Tool, d.Source.Extractor, d.Source.Location, d.Source.Repository, d.Source.SHA)
			if len(d.Topics) > 0 {
				s += " - Topics: " + strings.Join(d.Topics, ", ")
			}
			if len(d.DataStores) > 0 {
				s += " - data stores: " + strings.Join(d.DataStores, ", ")
			}
			return s
		})
		section("Publishes / Consumes", len(u.PublishesConsumes), func(i int) string {
			r := u.PublishesConsumes[i]
			what := "Topic"
			if r.JoinKey == domain.JoinMessageType {
				what = "Message type"
			}
			line := fmt.Sprintf("%s `%s` (%s)", what, r.Name, r.Provenance)
			if r.Direction != "" {
				line += fmt.Sprintf(" %s, joined on %s", r.Direction, r.JoinKey)
			}
			switch r.Configuration {
			case domain.ConfigConfirmed:
				line += " - confirmed by configuration"
			case domain.ConfigMismatch:
				line += " - mismatch: configuration does not list it"
			}
			return line
		})
		section("Shares data store", len(u.SharesDataStore), func(i int) string {
			s := u.SharesDataStore[i]
			return fmt.Sprintf("`%s` with %s (%s)", s.Name, keyList(s.With), s.Provenance)
		})
		section("Wraps", len(u.Wraps), func(i int) string {
			return fmt.Sprintf("the API of `%s` (%s)", u.Wraps[i].To, u.Wraps[i].Provenance)
		})
		section("Wrapped by (Client libraries)", len(u.WrappedBy), func(i int) string {
			return "`" + string(u.WrappedBy[i]) + "`: its users are direct users of this API, via the client"
		})
		section("External systems", len(u.ExternalSystems), func(i int) string {
			e := u.ExternalSystems[i]
			return fmt.Sprintf("%s via %s (%s)", e.Name, strings.Join(e.Via, ", "), e.Provenance)
		})
		writeComponents(&b, u)
		if err := writeFileAtomic(filepath.Join(dir, "units", UnitFile(u.Key)), []byte(b.String())); err != nil {
			return err
		}
	}
	return writeLayout(dir, repos, units)
}

// factDescription summarizes what a Unit fact contributes when it does not name the Unit itself.
func factDescription(f domain.UnitFact) string {
	if f.DisplayName != "" {
		return "unit `" + f.DisplayName + "`"
	}
	if f.Owner != "" {
		return "owner `" + f.Owner + "`"
	}
	var domains []string
	for _, d := range f.Domains {
		domains = append(domains, fmt.Sprintf("Domain `%s`", d))
	}
	for _, c := range f.Components {
		for _, d := range c.Domains {
			domains = append(domains, fmt.Sprintf("Domain `%s` on `%s`", d, c.Key))
		}
	}
	if len(domains) > 0 {
		return strings.Join(domains, ", ")
	}
	return "Map facts"
}

func keyList(ks []domain.UnitKey) string {
	parts := make([]string, len(ks))
	for i, k := range ks {
		parts[i] = "`" + string(k) + "`"
	}
	return strings.Join(parts, ", ")
}

// externalSystems links each External system, by name, to the Units that use it.
func externalSystems(units []core.MapUnit) []ExternalSystemUsers {
	by := map[string][]domain.UnitKey{}
	for _, u := range units {
		for _, e := range u.ExternalSystems {
			by[e.Name] = append(by[e.Name], u.Key)
		}
	}
	out := []ExternalSystemUsers{}
	for n, us := range by {
		out = append(out, ExternalSystemUsers{Name: n, Units: us})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ExternalSystemUsers is an External system and the Units that use it.
type ExternalSystemUsers struct {
	Name  string           `json:"name"`
	Units []domain.UnitKey `json:"units"`
}

func reqList(rs []domain.RequirementEntry) string {
	var parts []string
	for _, r := range rs {
		refs := strings.Join(r.Commits, ", ")
		for _, n := range r.PullRequests {
			refs = fmt.Sprintf("#%d ", n) + refs
		}
		id := string(r.ID)
		if r.URL != "" {
			id = fmt.Sprintf("[%s](%s)", id, r.URL)
		}
		part := fmt.Sprintf("%s (%s %s)", id, r.Source, refs)
		if r.Hint != "" {
			// The title is untrusted text: a double-backtick code span keeps it from reading as markdown.
			part += " — `` " + strings.Join(strings.Fields(r.Hint), " ") + " ``"
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return ""
	}
	return ": " + strings.Join(parts, "; ")
}

// yamlQ renders s as a double-quoted YAML scalar.
func yamlQ(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// writeFrontmatter opens a unit page with the YAML frontmatter of its identity fields.
func writeFrontmatter(b *strings.Builder, u core.MapUnit) {
	b.WriteString("---\n")
	fmt.Fprintf(b, "key: %s\nname: %s\nkind: %s\nrepository: %s\npath: %s\n",
		yamlQ(string(u.Key)), yamlQ(u.DisplayName), yamlQ(string(u.Kind)), yamlQ(string(u.Repository)), yamlQ(u.Path))
	if u.Owner != "" {
		fmt.Fprintf(b, "owner: %s\n", yamlQ(u.Owner))
	}
	if len(u.Domains) > 0 {
		qs := make([]string, len(u.Domains))
		for i, d := range u.Domains {
			qs[i] = yamlQ(d)
		}
		fmt.Fprintf(b, "domains: [%s]\n", strings.Join(qs, ", "))
	}
	b.WriteString("---\n\n")
}

// indexDomains is the Domain column of the index: direct Unit Domains plus the Domains of its Components,
// so a Unit that spans Domains through its Components is still discoverable from the index. map.json keeps
// the attachment level exact instead of copying Component Domains onto the Unit.
func indexDomains(u core.MapUnit) []string {
	seen := map[string]bool{}
	var out []string
	for _, d := range u.Domains {
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	for _, c := range u.Components {
		for _, d := range c.Domains {
			if !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	sort.Strings(out)
	return out
}

func joinOrDash(ss []string) string {
	if len(ss) == 0 {
		return "-"
	}
	return strings.Join(ss, ", ")
}

// capabilities is the Capabilities column of the index: the Unit profile's, or "-" while the profile is missing.
func capabilities(u core.MapUnit) string {
	if u.Profile == nil {
		return "-"
	}
	return joinOrDash(u.Profile.Capabilities)
}

// writeComponents renders one section per Component with the facts that belong to it: Domain, Entry points and
// Requirement history. Interfaces are not scoped to Components in the model, so a Component section lists them
// only when the data exists (today: never).
func writeComponents(b *strings.Builder, u core.MapUnit) {
	if len(u.Components) == 0 {
		return
	}
	b.WriteString("\n## Components\n\n")
	for _, c := range u.Components {
		fmt.Fprintf(b, "### %s (`%s`)\n\n", c.DisplayName, c.Key)
		if len(c.Domains) > 0 {
			fmt.Fprintf(b, "- Domain: %s\n", strings.Join(c.Domains, ", "))
		}
		if len(c.Aliases) > 0 {
			parts := make([]string, len(c.Aliases))
			for i, a := range c.Aliases {
				parts[i] = "`" + string(a) + "`"
			}
			fmt.Fprintf(b, "- alias %s\n", strings.Join(parts, ", "))
		}
		var eps []domain.EntryPoint
		for _, e := range u.EntryPoints {
			if e.Component == c.Key {
				eps = append(eps, e)
			}
		}
		if len(eps) > 0 {
			b.WriteString("- Entry points:\n")
			for _, e := range eps {
				fmt.Fprintf(b, "  - %s `%s` (%s)\n", e.Kind, e.Name, e.Source.Location)
			}
		}
		if len(c.Requirements) > 0 {
			b.WriteString("- Requirement history:\n")
			for i := range c.Requirements {
				b.WriteString("  - " + reqList(c.Requirements[i : i+1])[2:] + "\n")
			}
		}
		b.WriteString("\n")
	}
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

// writeEntryPoints lists every Entry point, one line each, grouped under its Interface in order of first
// appearance; entries with no Interface follow, commands in their own group.
func writeEntryPoints(b *strings.Builder, eps []domain.EntryPoint) {
	if len(eps) == 0 {
		return
	}
	b.WriteString("\n## Entry points\n")
	var titles []string
	groups := map[string][]domain.EntryPoint{}
	add := func(title string, e domain.EntryPoint) {
		if _, ok := groups[title]; !ok {
			titles = append(titles, title)
		}
		groups[title] = append(groups[title], e)
	}
	var commands, other []domain.EntryPoint
	for _, e := range eps {
		switch {
		case e.Interface != nil:
			add(fmt.Sprintf("%s %s", e.Interface.Kind, codeSpan(e.Interface.Name)), e)
		case e.Kind == domain.CommandEntry:
			commands = append(commands, e)
		default:
			other = append(other, e)
		}
	}
	for _, e := range commands {
		add("Commands", e)
	}
	for _, e := range other {
		add("Other", e)
	}
	for _, t := range titles {
		fmt.Fprintf(b, "\n### %s\n\n", t)
		for _, e := range groups[t] {
			name := codeSpan(e.Name)
			if t == "Other" {
				name = string(e.Kind) + " " + name
			}
			loc := e.Source.Location
			if e.Source.Line > 0 {
				loc += ":" + strconv.Itoa(e.Source.Line)
			}
			if e.URL != "" {
				fmt.Fprintf(b, "- %s ([%s](%s))\n", name, strings.NewReplacer("[", "\\[", "]", "\\]").Replace(loc), e.URL)
			} else {
				fmt.Fprintf(b, "- %s (%s)\n", name, codeSpan(loc))
			}
		}
	}
}

// codeSpan wraps s in a Markdown code span whose fence is longer than any backtick run inside, so a crafted
// name cannot end the span.
func codeSpan(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
	fence, run := "`", 0
	for _, r := range s {
		if r == '`' {
			run++
			for len(fence) <= run {
				fence += "`"
			}
		} else {
			run = 0
		}
	}
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") {
		s = " " + s + " "
	}
	return fence + s + fence
}

// writeFileAtomic writes data to a temporary file in path's folder and renames it over path, so a crash
// leaves either the old file or the new one whole, never a truncated one.
func writeFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, werr := f.Write(data)
	if werr == nil {
		werr = f.Sync()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmp, 0o644)
	}
	if werr == nil {
		werr = os.Rename(tmp, path)
	}
	if werr != nil {
		if rerr := os.Remove(tmp); rerr != nil && !os.IsNotExist(rerr) {
			werr = errors.Join(werr, fmt.Errorf("remove temporary file: %w", rerr))
		}
	}
	return werr
}

// unresolvedNote marks a Pin that is inherited from outside the Workspace.
func unresolvedNote(unresolved bool) string {
	if unresolved {
		return " (pin unresolved)"
	}
	return ""
}
