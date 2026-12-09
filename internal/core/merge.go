package core

import (
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/apoema/atlas/internal/domain"
)

type MapUnit struct {
	Key         domain.UnitKey        `json:"key"`
	DisplayName string                `json:"displayName"`
	Kind        domain.UnitKind       `json:"kind"`
	Repository  domain.RepositoryName `json:"repository"`
	Path        string                `json:"path"`
	// Owner comes from the Descriptor, then CODEOWNERS, else stays blank.
	Owner   string   `json:"owner,omitempty"`
	Domains []string `json:"domains,omitempty"`
	// Conflicts are disagreements between Extractors that no Descriptor settles.
	Conflicts []Conflict        `json:"conflicts"`
	Facts     []domain.UnitFact `json:"facts"`

	Components []domain.Component `json:"components"`
	// DependsOn are Depends on Relationships to Units that provide the dependency inside the Workspace.
	DependsOn         []DependsOn       `json:"dependsOn"`
	ExternalLibraries []ExternalLibrary `json:"externalLibraries"`
	UnresolvedUses    []UnresolvedUse   `json:"unresolvedUses"`

	Requirements []domain.RequirementEntry `json:"requirements"`
}

// Conflict flags that two Extractors of the same tier state different values for a field; Chosen is what the Map shows.
type Conflict struct {
	Field  string  `json:"field"`
	Chosen string  `json:"chosen"`
	Claims []Claim `json:"claims"`
}

type Claim struct {
	Value     string `json:"value"`
	Extractor string `json:"extractor"`
	Location  string `json:"location"`
}

type DependsOn struct {
	To  domain.UnitKey `json:"to"`
	Pin string         `json:"pin,omitempty"`
}

// ExternalLibrary is recorded by name and Pin only; it is never scanned.
type ExternalLibrary struct {
	Name string `json:"name"`
	Pin  string `json:"pin,omitempty"`
}

// UnresolvedUse is a dependency that looks Internal but has no provider in the Workspace.
type UnresolvedUse struct {
	Name string `json:"name"`
	Pin  string `json:"pin,omitempty"`
}

// Classifier decides Internal vs External from the Workspace's internal name prefixes and git organisations.
type Classifier struct{ Prefixes, Orgs []string }

func (c Classifier) Internal(d domain.Dependency) bool {
	if d.Kind == domain.PathDependency {
		return true
	}
	for _, p := range c.Prefixes {
		if strings.HasPrefix(d.Name, p) {
			return true
		}
	}
	if d.GitURL != "" {
		if n, err := domain.RepositoryNameOfRemote(d.GitURL); err == nil {
			for _, o := range c.Orgs {
				if strings.HasPrefix(string(n), o+"/") {
					return true
				}
			}
		}
	}
	return false
}

var rank = map[domain.Provenance]int{domain.Descriptor: 0, domain.Extracted: 1, domain.Inferred: 2}

// pick takes a field from the highest-precedence fact that states it (fs is sorted by precedence). Different values
// in that tier, with no Descriptor above them, are flagged as a Conflict.
func pick(fs []domain.UnitFact, field string, get func(domain.UnitFact) string) (string, *Conflict) {
	var claims []Claim
	vals := map[string]bool{}
	tier := -1
	for _, f := range fs {
		if v := get(f); v != "" && (tier < 0 || rank[f.Provenance] == tier) {
			tier = rank[f.Provenance]
			claims = append(claims, Claim{v, f.Source.Extractor, f.Source.Location})
			vals[v] = true
		}
	}
	if len(claims) == 0 {
		return "", nil
	}
	if tier == rank[domain.Descriptor] || len(vals) < 2 {
		return claims[0].Value, nil
	}
	return claims[0].Value, &Conflict{Field: field, Chosen: claims[0].Value, Claims: claims}
}

// MergeFacts merges facts by Unit key. For every field the precedence is Descriptor, then Extracted, then Inferred;
// a Descriptor can also remove Units and Components. Dependencies are classified with c, and Internal ones are
// resolved to the Unit providing the package by name (a Unit's display name or one of its Components' names).
// Output order is deterministic.
func MergeFacts(facts []domain.UnitFact, c Classifier) []MapUnit {
	byKey := map[domain.UnitKey][]domain.UnitFact{}
	for _, f := range facts {
		byKey[f.UnitKey] = append(byKey[f.UnitKey], f)
	}
	units := make([]MapUnit, 0, len(byKey))
	providers := map[string]domain.UnitKey{}
	provide := func(name string, k domain.UnitKey) {
		if cur, ok := providers[name]; !ok || k < cur {
			providers[name] = k
		}
	}
	for key, fs := range byKey {
		removed := false
		for _, f := range fs {
			removed = removed || f.Removed
		}
		if removed {
			continue
		}
		sort.SliceStable(fs, func(i, j int) bool { return rank[fs[i].Provenance] < rank[fs[j].Provenance] })
		b := fs[0]
		u := MapUnit{Key: key, Repository: b.Source.Repository, Path: b.Path, Facts: fs, Conflicts: []Conflict{},
			Components: []domain.Component{}, DependsOn: []DependsOn{}, ExternalLibraries: []ExternalLibrary{}, UnresolvedUses: []UnresolvedUse{}, Requirements: []domain.RequirementEntry{}}
		for _, p := range []struct {
			field string
			get   func(domain.UnitFact) string
			set   func(string)
		}{
			{"displayName", func(f domain.UnitFact) string { return f.DisplayName }, func(v string) { u.DisplayName = v }},
			{"kind", func(f domain.UnitFact) string { return string(f.Kind) }, func(v string) { u.Kind = domain.UnitKind(v) }},
			{"owner", func(f domain.UnitFact) string { return f.Owner }, func(v string) { u.Owner = v }},
		} {
			v, conflict := pick(fs, p.field, p.get)
			p.set(v)
			if conflict != nil {
				u.Conflicts = append(u.Conflicts, *conflict)
			}
		}
		provide(u.DisplayName, key)
		comps := map[domain.ComponentKey]*domain.Component{}
		gone := map[domain.ComponentKey]bool{}
		for _, f := range fs {
			u.Domains = appendNew(u.Domains, f.Domains...)
			for _, comp := range f.Components {
				gone[comp.Key] = gone[comp.Key] || comp.Removed
				if cur := comps[comp.Key]; cur == nil {
					comp := comp
					comps[comp.Key] = &comp
				} else {
					if cur.DisplayName == "" {
						cur.DisplayName = comp.DisplayName
					}
					cur.Domains = appendNew(cur.Domains, comp.Domains...)
				}
			}
		}
		sort.Strings(u.Domains)
		for k, comp := range comps {
			if gone[k] {
				continue
			}
			if comp.DisplayName == "" {
				comp.DisplayName = path.Base(comp.Path)
			}
			sort.Strings(comp.Domains)
			u.Components = append(u.Components, *comp)
			provide(comp.DisplayName, key)
		}
		sort.Slice(u.Components, func(i, j int) bool { return u.Components[i].Key < u.Components[j].Key })
		units = append(units, u)
	}
	sort.Slice(units, func(i, j int) bool { return units[i].Key < units[j].Key })
	for i := range units {
		u := &units[i]
		deps, ext, unres := map[DependsOn]bool{}, map[ExternalLibrary]bool{}, map[UnresolvedUse]bool{}
		for _, f := range u.Facts {
			for _, d := range f.Dependencies {
				switch to, ok := providers[d.Name]; {
				case !c.Internal(d):
					ext[ExternalLibrary{d.Name, d.Pin}] = true
				case !ok:
					unres[UnresolvedUse{d.Name, d.Pin}] = true
				case to != u.Key:
					deps[DependsOn{to, d.Pin}] = true
				}
			}
		}
		for k := range deps {
			u.DependsOn = append(u.DependsOn, k)
		}
		for k := range ext {
			u.ExternalLibraries = append(u.ExternalLibraries, k)
		}
		for k := range unres {
			u.UnresolvedUses = append(u.UnresolvedUses, k)
		}
		sort.Slice(u.DependsOn, func(i, j int) bool {
			return u.DependsOn[i].To+"@"+domain.UnitKey(u.DependsOn[i].Pin) < u.DependsOn[j].To+"@"+domain.UnitKey(u.DependsOn[j].Pin)
		})
		sort.Slice(u.ExternalLibraries, func(i, j int) bool {
			return u.ExternalLibraries[i].Name+"@"+u.ExternalLibraries[i].Pin < u.ExternalLibraries[j].Name+"@"+u.ExternalLibraries[j].Pin
		})
		sort.Slice(u.UnresolvedUses, func(i, j int) bool {
			return u.UnresolvedUses[i].Name+"@"+u.UnresolvedUses[i].Pin < u.UnresolvedUses[j].Name+"@"+u.UnresolvedUses[j].Pin
		})
	}
	return units
}

func appendNew(dst []string, vs ...string) []string {
	for _, v := range vs {
		if !slices.Contains(dst, v) {
			dst = append(dst, v)
		}
	}
	return dst
}
