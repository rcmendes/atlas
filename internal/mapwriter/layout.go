package mapwriter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

// Map is what map.json holds.
type Map struct {
	Repositories []Repository   `json:"repositories"`
	Units        []core.MapUnit `json:"units"`
	History      *History       `json:"requirementHistory"`
}

// Read loads the Map in dir; the bool is false when there is none or it cannot be read.
func Read(dir string) (Map, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, "map.json"))
	var m Map
	if err != nil || json.Unmarshal(raw, &m) != nil {
		return Map{}, false
	}
	return m, true
}

// ReadPrevious returns the Units of the Map already in dir, or nil when there is none.
func ReadPrevious(dir string) []core.MapUnit {
	m, _ := Read(dir)
	return m.Units
}

// pruneExcept removes what is in folder and not in keep (the pages of Repositories and Domains the Map no
// longer has), once every page of the new Map has been written.
func pruneExcept(folder string, keep map[string]bool) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if keep[e.Name()] {
			continue
		}
		if err := os.RemoveAll(filepath.Join(folder, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// writeLayout puts repositories/<name>.md and domains/<domain>.md into dir. Each page is replaced atomically
// and the pages the new Map no longer has are removed last, so a failure part-way leaves the last good pages.
func writeLayout(dir string, repos []Repository, units []core.MapUnit) error {
	for _, d := range []string{"repositories", "domains"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			return err
		}
	}
	repoPages, domainPages := map[string]bool{}, map[string]bool{}
	for _, r := range repos {
		var b strings.Builder
		fmt.Fprintf(&b, "# %s\n\n- Default branch: %s\n- Last scanned SHA: %s\n", r.Name, r.DefaultBranch, r.SHA)
		if len(r.Profiles) > 0 {
			fmt.Fprintf(&b, "- Workspace profiles: %s\n", strings.Join(r.Profiles, ", "))
		}
		owners := map[string]bool{}
		var held []core.MapUnit
		for _, u := range units {
			if u.Repository == r.Name {
				held = append(held, u)
				if u.Owner != "" {
					owners[u.Owner] = true
				}
			}
		}
		var ownerList []string
		for o := range owners {
			ownerList = append(ownerList, o)
		}
		sort.Strings(ownerList)
		if len(ownerList) > 0 {
			fmt.Fprintf(&b, "- Owners: %s\n", strings.Join(ownerList, ", "))
		}
		for _, d := range r.Docs {
			fmt.Fprintf(&b, "- Docs: %s\n", d)
		}
		if r.Partial {
			b.WriteString("- Partial: an Extractor stopped before reading the whole Repository, so some facts may be missing\n")
		}
		if len(r.Skipped) > 0 {
			b.WriteString("\n## Skipped path groups\n\n")
			for _, g := range r.Skipped {
				fmt.Fprintf(&b, "- `%s` (%s)\n", g.Path, g.Rule)
			}
		}
		b.WriteString("\n## Units\n\n")
		for _, u := range held {
			fmt.Fprintf(&b, "- [%s](../units/%s) (%s)\n", u.DisplayName, UnitFile(u.Key), u.Kind)
		}
		type deployment struct {
			unit core.MapUnit
			d    domain.Deployment
		}
		var deps []deployment
		for _, u := range units {
			for _, d := range u.Deployments {
				if d.Source.Repository == r.Name {
					deps = append(deps, deployment{u, d})
				}
			}
		}
		if len(deps) > 0 {
			b.WriteString("\n## Deployments\n\n")
			for _, dep := range deps {
				fmt.Fprintf(&b, "- [%s](../units/%s) deployed by %s (%s at %s)\n", dep.unit.DisplayName, UnitFile(dep.unit.Key), dep.d.Tool, dep.d.Source.Extractor, dep.d.Source.Location)
				if len(dep.d.Topics) > 0 {
					fmt.Fprintf(&b, "  - Topics: %s\n", strings.Join(dep.d.Topics, ", "))
				}
				if len(dep.d.DataStores) > 0 {
					fmt.Fprintf(&b, "  - Data stores: %s\n", strings.Join(dep.d.DataStores, ", "))
				}
			}
		}
		page := UnitFile(domain.UnitKey(r.Name))
		if err := writeFileAtomic(filepath.Join(dir, "repositories", page), []byte(b.String())); err != nil {
			return err
		}
		repoPages[page] = true
	}
	type entry struct{ comps, units []string }
	doms := map[string]*entry{}
	get := func(d string) *entry {
		if doms[d] == nil {
			doms[d] = &entry{}
		}
		return doms[d]
	}
	for _, u := range units {
		link := fmt.Sprintf("[%s](../units/%s) (%s)", u.DisplayName, UnitFile(u.Key), u.Kind)
		for _, d := range u.Domains {
			get(d).units = append(get(d).units, link)
		}
		for _, c := range u.Components {
			for _, d := range c.Domains {
				get(d).comps = append(get(d).comps, fmt.Sprintf("%s (`%s`) in [%s](../units/%s)", c.DisplayName, c.Key, u.DisplayName, UnitFile(u.Key)))
			}
		}
	}
	names := make([]string, 0, len(doms))
	for d := range doms {
		names = append(names, d)
	}
	sort.Strings(names)
	for _, d := range names {
		var b strings.Builder
		fmt.Fprintf(&b, "# %s\n", d)
		for _, sec := range []struct {
			title string
			items []string
		}{{"Components", doms[d].comps}, {"Units", doms[d].units}} {
			if len(sec.items) == 0 {
				continue
			}
			fmt.Fprintf(&b, "\n## %s\n\n", sec.title)
			for _, it := range sec.items {
				b.WriteString("- " + it + "\n")
			}
		}
		page := UnitFile(domain.UnitKey(d))
		if err := writeFileAtomic(filepath.Join(dir, "domains", page), []byte(b.String())); err != nil {
			return err
		}
		domainPages[page] = true
	}
	if err := pruneExcept(filepath.Join(dir, "repositories"), repoPages); err != nil {
		return err
	}
	return pruneExcept(filepath.Join(dir, "domains"), domainPages)
}
