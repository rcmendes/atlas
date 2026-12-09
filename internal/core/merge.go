package core

import (
	"path"
	"regexp"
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
	// Aliases are the keys this Unit had before it moved.
	Aliases []domain.UnitKey `json:"aliases,omitempty"`
	// Conflicts are disagreements between Extractors that no Descriptor settles.
	Conflicts []Conflict        `json:"conflicts"`
	Facts     []domain.UnitFact `json:"facts"`

	Components []domain.Component `json:"components"`
	// DependsOn are Depends on Relationships to Units that provide the dependency inside the Workspace.
	DependsOn         []DependsOn       `json:"dependsOn"`
	ExternalLibraries []ExternalLibrary `json:"externalLibraries"`
	UnresolvedUses    []UnresolvedUse   `json:"unresolvedUses"`
	// InfraUses are env vars that point at infrastructure or data stores; they are kept apart from
	// service-to-service uses so UnresolvedUses stays actionable.
	InfraUses []string `json:"infraUses"`

	Requirements []domain.RequirementEntry `json:"requirements"`
	Interfaces   []domain.Interface        `json:"interfaces"`
	// Calls are Calls Relationships to Units whose HTTP Interface this Unit uses.
	Calls []Call `json:"calls"`
	// PublishesConsumes are Publishes / Consumes Relationships to Units whose Deployment facts name
	// the same Topic; direction (who publishes, who consumes) is not read, so the pair is symmetric.
	PublishesConsumes []TopicLink `json:"publishesConsumes"`
	// SharedDataStores are Shares data store Relationships to Units whose Deployment facts name the
	// same data store.
	SharedDataStores []DataStoreLink `json:"sharedDataStores"`
	// PinnedContracts are used Interfaces fixed by a Pin (Extracted, from Convention rules).
	PinnedContracts []PinnedContract `json:"pinnedContracts"`

	Deployments []domain.Deployment `json:"deployments"`
	// Bundles are Bundles Relationships to Units whose build output this Unit packages.
	Bundles []Bundle `json:"bundles"`
	// AffectedBy lists the Units whose change affects this one (impact analysis).
	AffectedBy []domain.UnitKey `json:"affectedBy"`

	// Fingerprint and TreeHash describe the Unit now: its structural Extracted facts and the git tree under its path.
	Fingerprint string `json:"fingerprint"`
	TreeHash    string `json:"treeHash,omitempty"`
	// Profile is the persistent Unit profile, nil while missing.
	Profile *StoredProfile `json:"profile,omitempty"`
}

// PinnedContract links to the provider's HTTP Interface (To, Interface) when the provider is in the Workspace.
type PinnedContract struct {
	Provider  domain.RepositoryName `json:"provider"`
	Asset     string                `json:"asset"`
	Pin       string                `json:"pin"`
	To        domain.UnitKey        `json:"to,omitempty"`
	Interface string                `json:"interface,omitempty"`
}

// Call is matched by contract (Extracted: the use names a host the provider's contract declares) or by name heuristics (Inferred).
// Via is the env var name or host the use was recognised by.
type Call struct {
	To         domain.UnitKey    `json:"to"`
	Via        string            `json:"via"`
	Provenance domain.Provenance `json:"provenance"`
}

// TopicLink is one side of a Publishes / Consumes Relationship: this Unit and To both name Topic in
// their Deployment facts. Provenance is the weaker of the two sides' Deployment fact provenances.
type TopicLink struct {
	To         domain.UnitKey    `json:"to"`
	Topic      string            `json:"topic"`
	Provenance domain.Provenance `json:"provenance"`
}

// DataStoreLink is one side of a Shares data store Relationship over the data store both Units name.
type DataStoreLink struct {
	To         domain.UnitKey    `json:"to"`
	Store      string            `json:"store"`
	Provenance domain.Provenance `json:"provenance"`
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

// InternalName reports whether a free-form name (an env var or host label) plausibly references an Internal
// service: normalised to lower-case hyphenated form, it carries an internal prefix or git-organisation token,
// so ACME_BILLING_URL reads as acme-billing-url while STRIPE_API_URL stays External.
func (c Classifier) InternalName(name string) bool {
	n := strings.ToLower(strings.ReplaceAll(name, "_", "-"))
	for _, p := range c.Prefixes {
		if p = strings.ToLower(strings.ReplaceAll(p, "_", "-")); strings.HasPrefix(n, p) {
			return true
		}
	}
	for _, o := range c.Orgs {
		if o = strings.ToLower(o); n == o || strings.HasPrefix(n, o+"-") {
			return true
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
			Components: []domain.Component{}, DependsOn: []DependsOn{}, ExternalLibraries: []ExternalLibrary{}, UnresolvedUses: []UnresolvedUse{}, InfraUses: []string{}, Requirements: []domain.RequirementEntry{}, Interfaces: []domain.Interface{}, Calls: []Call{}, PinnedContracts: []PinnedContract{}, PublishesConsumes: []TopicLink{}, SharedDataStores: []DataStoreLink{}}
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
		mergeDeploySignals(&u, fs)
		for _, f := range fs {
			if f.Profile != nil && f.Provenance == domain.Descriptor {
				u.Profile = &StoredProfile{UnitProfile: *f.Profile, Provenance: domain.Descriptor}
				break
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
		calls, unresUses, pinned := map[Call]bool{}, map[string]bool{}, map[PinnedContract]bool{}
		infra := map[string]bool{}
		for _, f := range u.Facts {
			u.Interfaces = append(u.Interfaces, f.Provides...)
			for _, use := range f.Uses {
				if use.Kind == domain.InfraVarUse {
					infra[use.Name] = true
					continue
				}
				if use.Kind == domain.ContractUse {
					pc := PinnedContract{Provider: use.Provider, Asset: use.Name, Pin: use.Pin}
					pc.To, pc.Interface = contractProvider(units, use)
					pinned[pc] = true
					continue
				}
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
				// Unresolved uses are scoped to dependencies that look Internal: env vars only when their
				// name carries an internal prefix or org, hosts only when they use an internal host pattern.
				case !ok && use.Kind == domain.EnvVarUse && c.InternalName(use.Name):
					unresUses[use.Name] = true
				case !ok && use.Kind == domain.HostUse && internalHost(use.Name):
					unresUses[use.Name] = true
				}
			}
		}
		for pc := range pinned {
			u.PinnedContracts = append(u.PinnedContracts, pc)
		}
		sort.Slice(u.PinnedContracts, func(i, j int) bool {
			a, b := u.PinnedContracts[i], u.PinnedContracts[j]
			return string(a.Provider)+"/"+a.Asset+"@"+a.Pin < string(b.Provider)+"/"+b.Asset+"@"+b.Pin
		})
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
		for n := range infra {
			u.InfraUses = append(u.InfraUses, n)
		}
		sort.Strings(u.InfraUses)
		sort.Slice(u.DependsOn, func(i, j int) bool {
			return u.DependsOn[i].To+"@"+domain.UnitKey(u.DependsOn[i].Pin) < u.DependsOn[j].To+"@"+domain.UnitKey(u.DependsOn[j].Pin)
		})
		sort.Slice(u.ExternalLibraries, func(i, j int) bool {
			return u.ExternalLibraries[i].Name+"@"+u.ExternalLibraries[i].Pin < u.ExternalLibraries[j].Name+"@"+u.ExternalLibraries[j].Pin
		})
		sort.Slice(u.UnresolvedUses, func(i, j int) bool {
			return u.UnresolvedUses[i].Name+"@"+u.UnresolvedUses[i].Pin < u.UnresolvedUses[j].Name+"@"+u.UnresolvedUses[j].Pin
		})
		u.Fingerprint = fingerprint(*u)
	}
	linkSharedNames(units)
	return units
}

// linkSharedNames derives Publishes / Consumes and Shares data store Relationships: Units whose
// Deployment facts name the same Topic or data store are linked, on both sides, with the weaker of the
// two Deployment fact provenances. Units are already sorted by key, so output order is deterministic.
func linkSharedNames(units []MapUnit) {
	type side struct {
		idx  int
		prov domain.Provenance
	}
	collect := func(pick func(domain.Deployment) []string) []map[string]side {
		out := make([]map[string]side, len(units))
		for i := range units {
			out[i] = map[string]side{}
			for _, f := range units[i].Facts {
				for _, d := range f.Deployments {
					for _, n := range pick(d) {
						if n == "" {
							continue
						}
						if cur, ok := out[i][n]; !ok || rank[f.Provenance] < rank[cur.prov] {
							out[i][n] = side{i, f.Provenance}
						}
					}
				}
			}
		}
		return out
	}
	weaker := func(a, b domain.Provenance) domain.Provenance {
		if rank[a] > rank[b] {
			return a
		}
		return b
	}
	topics, stores := collect(func(d domain.Deployment) []string { return d.Topics }),
		collect(func(d domain.Deployment) []string { return d.DataStores })
	byTopic, byStore := map[string][]side{}, map[string][]side{}
	for i := range units {
		for n, s := range topics[i] {
			byTopic[n] = append(byTopic[n], s)
		}
		for n, s := range stores[i] {
			byStore[n] = append(byStore[n], s)
		}
	}
	for name, sides := range byTopic {
		sort.Slice(sides, func(i, j int) bool { return units[sides[i].idx].Key < units[sides[j].idx].Key })
		for i := 0; i < len(sides); i++ {
			for j := i + 1; j < len(sides); j++ {
				a, b := sides[i], sides[j]
				prov := weaker(a.prov, b.prov)
				units[a.idx].PublishesConsumes = append(units[a.idx].PublishesConsumes,
					TopicLink{To: units[b.idx].Key, Topic: name, Provenance: prov})
				units[b.idx].PublishesConsumes = append(units[b.idx].PublishesConsumes,
					TopicLink{To: units[a.idx].Key, Topic: name, Provenance: prov})
			}
		}
	}
	for name, sides := range byStore {
		sort.Slice(sides, func(i, j int) bool { return units[sides[i].idx].Key < units[sides[j].idx].Key })
		for i := 0; i < len(sides); i++ {
			for j := i + 1; j < len(sides); j++ {
				a, b := sides[i], sides[j]
				prov := weaker(a.prov, b.prov)
				units[a.idx].SharedDataStores = append(units[a.idx].SharedDataStores,
					DataStoreLink{To: units[b.idx].Key, Store: name, Provenance: prov})
				units[b.idx].SharedDataStores = append(units[b.idx].SharedDataStores,
					DataStoreLink{To: units[a.idx].Key, Store: name, Provenance: prov})
			}
		}
	}
	for i := range units {
		sort.Slice(units[i].PublishesConsumes, func(a, b int) bool {
			x, y := units[i].PublishesConsumes[a], units[i].PublishesConsumes[b]
			return x.To+"/"+domain.UnitKey(x.Topic) < y.To+"/"+domain.UnitKey(y.Topic)
		})
		sort.Slice(units[i].SharedDataStores, func(a, b int) bool {
			x, y := units[i].SharedDataStores[a], units[i].SharedDataStores[b]
			return x.To+"/"+domain.UnitKey(x.Store) < y.To+"/"+domain.UnitKey(y.Store)
		})
	}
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

func appendNew(dst []string, vs ...string) []string {
	for _, v := range vs {
		if !slices.Contains(dst, v) {
			dst = append(dst, v)
		}
	}
	return dst
}

// contractProvider finds the HTTP Interface a pinned contract asset names: a document of that file name in the provider Repository.
func contractProvider(units []MapUnit, use domain.InterfaceUse) (domain.UnitKey, string) {
	for _, u := range units {
		for _, f := range u.Facts {
			for _, in := range f.Provides {
				if in.Kind == domain.HTTP && in.Source.Repository == use.Provider && path.Base(in.Source.Location) == path.Base(use.Name) {
					return u.Key, in.Name
				}
			}
		}
	}
	return "", ""
}
