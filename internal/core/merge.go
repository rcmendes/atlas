package core

import (
	"path"
	"regexp"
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
	Facts       []domain.UnitFact     `json:"facts"`

	Components []domain.Component `json:"components"`
	// DependsOn are Depends on Relationships to Units that provide the dependency inside the Workspace.
	DependsOn         []DependsOn       `json:"dependsOn"`
	ExternalLibraries []ExternalLibrary `json:"externalLibraries"`
	UnresolvedUses    []UnresolvedUse   `json:"unresolvedUses"`

	Interfaces []domain.Interface `json:"interfaces"`
	// Calls are Calls Relationships to Units whose HTTP Interface this Unit uses.
	Calls []Call `json:"calls"`
}

// Call is matched by contract (Extracted: the use names a host the provider's contract declares) or by name heuristics (Inferred).
// Via is the env var name or host the use was recognised by.
type Call struct {
	To         domain.UnitKey    `json:"to"`
	Via        string            `json:"via"`
	Provenance domain.Provenance `json:"provenance"`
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

// MergeFacts merges facts by Unit key; Extracted beats Inferred for name and kind. Output order is deterministic.
// Dependencies are classified with c, and Internal ones are resolved to the Unit providing the package by name
// (a Unit's display name or one of its Components' names).
// shortcut: no Descriptor tier and no conflict flagging yet; add with the Descriptor reader.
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
		sort.SliceStable(fs, func(i, j int) bool {
			return fs[i].Provenance == domain.Extracted && fs[j].Provenance != domain.Extracted
		})
		b := fs[0]
		u := MapUnit{Key: key, DisplayName: b.DisplayName, Kind: b.Kind, Repository: b.Source.Repository, Path: b.Path, Facts: fs,
			Components: []domain.Component{}, DependsOn: []DependsOn{}, ExternalLibraries: []ExternalLibrary{}, UnresolvedUses: []UnresolvedUse{}, Interfaces: []domain.Interface{}, Calls: []Call{}}
		provide(b.DisplayName, key)
		seen := map[domain.ComponentKey]bool{}
		for _, f := range fs {
			for _, comp := range f.Components {
				if !seen[comp.Key] {
					seen[comp.Key] = true
					u.Components = append(u.Components, comp)
					provide(comp.DisplayName, key)
				}
			}
		}
		sort.Slice(u.Components, func(i, j int) bool { return u.Components[i].Key < u.Components[j].Key })
		units = append(units, u)
	}
	sort.Slice(units, func(i, j int) bool { return units[i].Key < units[j].Key })
	hostProv, nameProv := map[domain.Host]domain.UnitKey{}, map[string]domain.UnitKey{}
	for _, u := range units {
		for _, f := range u.Facts {
			for _, in := range f.Provides {
				if in.Kind != domain.HTTP {
					continue
				}
				for _, h := range in.BaseHosts {
					if _, ok := hostProv[h]; !ok {
						hostProv[h] = u.Key
					}
				}
				for _, n := range []string{in.Name, u.DisplayName, path.Base(string(u.Key))} {
					if _, ok := nameProv[stem(n)]; !ok && stem(n) != "" {
						nameProv[stem(n)] = u.Key
					}
				}
			}
		}
	}
	for i := range units {
		u := &units[i]
		calls, unresUses := map[Call]bool{}, map[string]bool{}
		for _, f := range u.Facts {
			u.Interfaces = append(u.Interfaces, f.Provides...)
			for _, use := range f.Uses {
				to, prov, ok := domain.UnitKey(""), domain.Inferred, false
				if use.Kind == domain.HostUse {
					to, ok = hostProv[domain.Host(use.Name)]
					prov = domain.Extracted
				}
				if !ok {
					name := use.Name
					if use.Kind == domain.HostUse { // first label of the host
						name, _, _ = strings.Cut(name, ".")
					}
					if st := stem(name); st != "" {
						to, ok = nameProv[st]
					}
					prov = domain.Inferred
				}
				switch {
				case ok && to != u.Key:
					calls[Call{to, use.Name, prov}] = true
				case !ok && (use.Kind == domain.EnvVarUse || internalHost(use.Name)):
					unresUses[use.Name] = true
				}
			}
		}
		for c := range calls {
			u.Calls = append(u.Calls, c)
		}
		sort.Slice(u.Calls, func(i, j int) bool {
			return u.Calls[i].To+"/"+domain.UnitKey(u.Calls[i].Via) < u.Calls[j].To+"/"+domain.UnitKey(u.Calls[j].Via)
		})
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
		for n := range unresUses {
			u.UnresolvedUses = append(u.UnresolvedUses, UnresolvedUse{Name: n})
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

var (
	nonAlnum   = regexp.MustCompile(`[^a-z0-9]`)
	stemSuffix = regexp.MustCompile(`(baseurl|url|uri|host|endpoint|service|api|svc)+$`)
)

// stem reduces an env var name, host label or service name to a comparable form: BILLING_SERVICE_URL, billing-api
// and "Billing API" all give "billing".
// shortcut: name heuristics only; a stem that is itself a suffix word collapses to empty and never matches.
func stem(name string) string {
	n := strings.ToLower(name)
	return stemSuffix.ReplaceAllString(nonAlnum.ReplaceAllString(n, ""), "")
}

// internalHost says whether an unmatched host is likely a Workspace service rather than a third party.
func internalHost(h string) bool {
	return !strings.Contains(h, ".") || strings.HasSuffix(h, ".svc") || strings.HasSuffix(h, ".local") ||
		strings.HasSuffix(h, ".internal") || strings.HasSuffix(h, ".svc.cluster.local")
}
