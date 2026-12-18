package core

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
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
	// ExternalSystems are third-party services (payment, auth, storage providers and the like) this Unit calls,
	// recorded by name: unmatched hosts and non-Internal env vars that name the same system are one entry.
	ExternalSystems []ExternalSystem `json:"externalSystems"`
	// PublishesConsumes are the Topics (message brokers) the Unit publishes to or consumes from, each with a direction.
	// A Deployment's Topics never create one on their own, as they carry no direction (ADR-0017); a Topic ACL Convention
	// rule adds directed entries (see LinkTopicGrants) and source adds the rest (see LinkMessageTypes).
	PublishesConsumes []TopicRelationship `json:"publishesConsumes"`
	// DataStores are the data stores the Unit's Deployment links it to; SharesDataStore lists the other Units
	// linked to the same store (same deployment file and store name).
	DataStores      []Resource    `json:"dataStores"`
	SharesDataStore []SharedStore `json:"sharesDataStore"`
	// Wraps are the Units whose HTTP API this Library unit (a Client library) calls; WrappedBy is the inverse, so
	// users of the client count as users of the API ("via <client>").
	Wraps     []Wrap           `json:"wraps"`
	WrappedBy []domain.UnitKey `json:"wrappedBy"`

	Requirements []domain.RequirementEntry `json:"requirements"`
	Interfaces   []domain.Interface        `json:"interfaces"`
	// UsedInterfaces are the Interfaces the Unit uses that no other field shows: the Message types its listeners
	// consume and its publish sites publish (Direction), each with the Topics it travels on, sorted by name.
	UsedInterfaces []domain.Interface `json:"usedInterfaces,omitempty"`
	// Calls are Calls Relationships to Units whose HTTP Interface this Unit uses.
	Calls []Call `json:"calls"`
	// PinnedContracts are used Interfaces fixed by a Pin (Extracted, from Convention rules).
	PinnedContracts []PinnedContract `json:"pinnedContracts"`

	Deployments []domain.Deployment `json:"deployments"`
	// Bundles are Bundles Relationships to Units whose build output this Unit packages.
	Bundles []Bundle `json:"bundles"`
	// EntryPoints are the places where control or data enters the Unit or one of its Components.
	EntryPoints []domain.EntryPoint `json:"entryPoints"`
	// AffectedBy lists the Units whose change affects this one (impact analysis).
	AffectedBy []domain.UnitKey `json:"affectedBy"`

	// Fingerprint and TreeHash describe the Unit now: its structural Extracted facts and the git tree under its path.
	Fingerprint string `json:"fingerprint"`
	TreeHash    string `json:"treeHash,omitempty"`
	// Profile is the persistent Unit profile, nil while missing.
	Profile *StoredProfile `json:"profile,omitempty"`
}

// ExternalSystem is a third-party system by name; Via lists the env vars and hosts that point at it.
type ExternalSystem struct {
	Name       string            `json:"name"`
	Via        []string          `json:"via"`
	Provenance domain.Provenance `json:"provenance"`
}

// UnmarshalJSON accepts the older Map format, where an External system was a bare string, so profiles survive the upgrade.
func (e *ExternalSystem) UnmarshalJSON(b []byte) error {
	var name string
	if json.Unmarshal(b, &name) == nil {
		*e = ExternalSystem{Name: name, Via: []string{name}, Provenance: domain.Inferred}
		return nil
	}
	type plain ExternalSystem
	return json.Unmarshal(b, (*plain)(e))
}

// Resource is a data store named by a deployment file or an env var; always Inferred.
type Resource struct {
	Name       string            `json:"name"`
	Provenance domain.Provenance `json:"provenance"`
}

// TopicRelationship is a Topic a Unit is wired to. A Topic named by deployment config has no Direction, JoinKey or
// Source; one stated by a Topic ACL file has all three: the Unit that writes the Topic publishes it and a Unit that
// reads it consumes it, joined on the Topic. Maps written before Direction existed hold only Name and Provenance.
type TopicRelationship struct {
	Name       string            `json:"name"`
	Provenance domain.Provenance `json:"provenance"`
	Direction  domain.Direction  `json:"direction,omitempty"`
	JoinKey    domain.JoinKey    `json:"joinKey,omitempty"`
	// Source is the file that states the Direction.
	Source *domain.Source `json:"source,omitempty"`
	// Configuration is set on an Extracted entry when a Topic ACL file names the Unit: confirmed when it lists the Topic
	// with this direction, mismatch when it does not. It is empty where no configuration speaks to the entry.
	Configuration domain.ConfigStatus `json:"configuration,omitempty"`
}

// SharedStore says other Units are linked to the same data store.
type SharedStore struct {
	Name       string            `json:"name"`
	With       []domain.UnitKey  `json:"with"`
	Provenance domain.Provenance `json:"provenance"`
}

// Wrap says a Library unit is a Client library for the Service unit To; Provenance follows how the call was matched.
type Wrap struct {
	To         domain.UnitKey    `json:"to"`
	Provenance domain.Provenance `json:"provenance"`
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
	// Interface names the provider Interface the Call reaches when it is known: the GraphQL Interface a codegen
	// config's schema resolved to. Empty for HTTP Calls, which Via describes.
	Interface string `json:"interface,omitempty"`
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
	// PinUnresolved is set when the Pin is inherited and its source is outside the Workspace; the Pin is never guessed.
	PinUnresolved bool `json:"pinUnresolved,omitempty"`
}

// ExternalLibrary is recorded by name, Pin and the declaring module (Component), one entry per declaring module; it is
// never scanned.
type ExternalLibrary struct {
	Name string `json:"name"`
	// Component is the module that declares the library, empty when the Unit itself declares it.
	Component     domain.ComponentKey `json:"component,omitempty"`
	Pin           string              `json:"pin,omitempty"`
	PinUnresolved bool                `json:"pinUnresolved,omitempty"`
}

// UnresolvedUse is a dependency that looks Internal but has no provider in the Workspace.
type UnresolvedUse struct {
	Name          string `json:"name"`
	Pin           string `json:"pin,omitempty"`
	PinUnresolved bool   `json:"pinUnresolved,omitempty"`
	// Kind says what was unresolved when it is not a dependency: "message-type" for a listener payload type.
	Kind string `json:"kind,omitempty"`
}

// GraphQLSchemaKind is the UnresolvedUse kind of a GraphQL codegen schema no Unit of the Workspace provides.
const GraphQLSchemaKind = "graphql-schema"

// MessageTypeKind is the UnresolvedUse kind of a listener payload type that could not be resolved.
const MessageTypeKind = "message-type"

// Classifier decides Internal vs External from the Workspace's own name prefixes and Git owners, and the old
// internal key's host-less git organisations. A git URL under an Excluded Git owner is never Internal.
type Classifier struct {
	Prefixes, Orgs []string
	Owners         []domain.GitOwner
	Excluded       []domain.GitOwner
}

// Internal reports whether d is a path dependency, starts with an own prefix, or has a git URL under an own Git owner,
// and its git URL is under no excluded Git owner: a prefix never makes a third-party package Internal.
func (c Classifier) Internal(d domain.Dependency) bool {
	if d.Kind == domain.PathDependency {
		return true
	}
	if d.GitURL != "" {
		if owner, err := domain.GitOwnerOfRemote(d.GitURL); err == nil {
			for _, o := range c.Excluded {
				if o.Covers(owner) {
					return false
				}
			}
		}
	}
	for _, p := range c.Prefixes {
		if strings.HasPrefix(d.Name, p) {
			return true
		}
	}
	if d.GitURL != "" {
		if owner, err := domain.GitOwnerOfRemote(d.GitURL); err == nil {
			for _, o := range c.Owners {
				if o.Covers(owner) {
					return true
				}
			}
			for _, o := range c.Orgs {
				// shortcut: internal.git_orgs names carry no host, so each is read on the dependency's own host; profiles bring full Git owners.
				if domain.GitOwner(owner.Host() + "/" + o).Covers(owner) {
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
	facts = promoteConsumed(facts)
	byKey := map[domain.UnitKey][]domain.UnitFact{}
	for _, f := range facts {
		byKey[f.UnitKey] = append(byKey[f.UnitKey], f)
	}
	pins := newPinIndex(byKey)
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
			Components: []domain.Component{}, DependsOn: []DependsOn{}, ExternalLibraries: []ExternalLibrary{}, UnresolvedUses: []UnresolvedUse{}, InfraUses: []string{}, ExternalSystems: []ExternalSystem{}, PublishesConsumes: []TopicRelationship{}, DataStores: []Resource{}, SharesDataStore: []SharedStore{}, Wraps: []Wrap{}, WrappedBy: []domain.UnitKey{}, Requirements: []domain.RequirementEntry{}, Interfaces: []domain.Interface{}, Calls: []Call{}, PinnedContracts: []PinnedContract{}, EntryPoints: []domain.EntryPoint{}}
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
				// A published package name resolves Internal dependencies to its provider, like a Display name does.
				if in.Kind == domain.Package {
					provide(in.Name, u.Key)
					continue
				}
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
		msgs, unresPayloads, unresSchemas := map[string]*domain.Interface{}, map[string]bool{}, map[string]bool{}
		infra, extSystems := map[string]bool{}, map[string]map[string]bool{}
		brokerEnv := map[string]bool{}
		extSystem := func(use domain.InterfaceUse) {
			n := systemName(use)
			if extSystems[n] == nil {
				extSystems[n] = map[string]bool{}
			}
			extSystems[n][use.Name] = true
		}
		type epID struct {
			component domain.ComponentKey
			kind      domain.EntryPointKind
			name      string
			iface     domain.InterfaceRef
			file      string // set for contract operations only
		}
		eps := map[epID]domain.EntryPoint{}
		for _, f := range u.Facts {
			u.Interfaces = append(u.Interfaces, f.Provides...)
			for _, e := range f.EntryPoints {
				// Facts are sorted by precedence, so the first claim of an entry point wins.
				id := epID{component: e.Component, kind: e.Kind, name: e.Name}
				if e.Interface != nil {
					id.iface, id.file = *e.Interface, e.Source.Location
				}
				if _, ok := eps[id]; !ok {
					eps[id] = e
				}
			}
			for _, use := range f.Uses {
				switch use.Kind {
				case domain.MessageUse:
					// A consumed Message type has no Direction, as in maps written before publish sites were read.
					var dir domain.Direction
					if use.Direction == domain.Publishes {
						dir = domain.Publishes
					}
					mk := string(dir) + " " + use.Name
					in := msgs[mk]
					if in == nil {
						in = &domain.Interface{Kind: domain.Message, Name: use.Name, Provenance: f.Provenance, Source: use.Source, Direction: dir}
						msgs[mk] = in
					} else if srcBefore(use.Source, in.Source) {
						in.Source = use.Source
					}
					in.Topics = appendNew(in.Topics, use.Topics...)
					continue
				case domain.UnresolvedPayloadUse:
					unresPayloads[use.Name] = true
					continue
				case domain.TopicUse:
					// Joined with the other Units' uses by LinkMessageTypes, which reads the facts.
					continue
				case domain.GraphQLSchemaUse:
					// A schema is matched against GraphQL Interfaces already extracted; one match or it is listed.
					switch to, iface, found := schemaProvider(units, use.Name); {
					case !found:
						unresSchemas[use.Name] = true
					case to == u.Key: // the only match is the client Unit itself: no Call to itself, but listed
						unresSchemas[use.Name] = true
					default:
						calls[Call{To: to, Via: use.Name, Provenance: domain.Extracted, Interface: iface}] = true
					}
					continue
				}
				if use.Kind == domain.InfraVarUse {
					infra[use.Name] = true
					if hasToken(use.Name, messagingTokens) && !brokerEnv[use.Name] {
						brokerEnv[use.Name] = true
						u.Deployments = append(u.Deployments, domain.Deployment{Tool: "Environment variable", Unit: u.Key,
							Topics: []string{use.Name}, BrokerLevel: true, Source: use.Source})
					}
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
					calls[Call{To: to, Via: use.Name, Provenance: prov}] = true
				// Unresolved uses are scoped to dependencies that look Internal: env vars only when their
				// name carries an internal prefix or org, hosts only when they use an internal host pattern.
				// Everything else unmatched is an External system (a payment, auth or storage provider
				// and the like), recorded by name so integration work can find who talks to it.
				case !ok && use.Kind == domain.EnvVarUse && c.InternalName(use.Name):
					unresUses[use.Name] = true
				case !ok && use.Kind == domain.EnvVarUse:
					extSystem(use)
				case !ok && use.Kind == domain.HostUse && internalHost(use.Name):
					unresUses[use.Name] = true
				case !ok && use.Kind == domain.HostUse:
					extSystem(use)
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
		for _, e := range eps {
			u.EntryPoints = append(u.EntryPoints, e)
		}
		sort.Slice(u.EntryPoints, func(i, j int) bool {
			a, b := u.EntryPoints[i], u.EntryPoints[j]
			if ka, kb := string(a.Component)+"/"+string(a.Kind), string(b.Component)+"/"+string(b.Kind); ka != kb {
				return ka < kb
			}
			if a.Interface != nil && b.Interface != nil { // contract operations: Interface, file, line
				if ia, ib := string(a.Interface.Kind)+"/"+a.Interface.Name, string(b.Interface.Kind)+"/"+b.Interface.Name; ia != ib {
					return ia < ib
				}
				if a.Source.Location != b.Source.Location {
					return a.Source.Location < b.Source.Location
				}
				if a.Source.Line != b.Source.Line {
					return a.Source.Line < b.Source.Line
				}
			}
			return a.Name < b.Name
		})
		sort.Slice(u.Calls, func(i, j int) bool {
			return u.Calls[i].To+"/"+domain.UnitKey(u.Calls[i].Via) < u.Calls[j].To+"/"+domain.UnitKey(u.Calls[j].Via)
		})
		deps, ext, unres := map[DependsOn]bool{}, map[ExternalLibrary]bool{}, map[UnresolvedUse]bool{}
		for _, f := range u.Facts {
			for _, d := range f.Dependencies {
				pin, pinUnresolved := pins.pinOf(d)
				switch to, ok := providers[d.Name]; {
				case !c.Internal(d):
					ext[ExternalLibrary{Name: d.Name, Component: d.Component, Pin: pin, PinUnresolved: pinUnresolved}] = true
				case !ok:
					unres[UnresolvedUse{Name: d.Name, Pin: pin, PinUnresolved: pinUnresolved}] = true
				case to != u.Key:
					deps[DependsOn{To: to, Pin: pin, PinUnresolved: pinUnresolved}] = true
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
		for n := range unresPayloads {
			u.UnresolvedUses = append(u.UnresolvedUses, UnresolvedUse{Name: n, Kind: MessageTypeKind})
		}
		for n := range unresSchemas {
			u.UnresolvedUses = append(u.UnresolvedUses, UnresolvedUse{Name: n, Kind: GraphQLSchemaKind})
		}
		for _, in := range msgs {
			sort.Strings(in.Topics)
			u.UsedInterfaces = append(u.UsedInterfaces, *in)
		}
		sort.Slice(u.UsedInterfaces, func(i, j int) bool {
			a, b := u.UsedInterfaces[i], u.UsedInterfaces[j]
			return a.Name+" "+string(a.Direction) < b.Name+" "+string(b.Direction)
		})
		for n := range infra {
			u.InfraUses = append(u.InfraUses, n)
		}
		for n, via := range extSystems {
			es := ExternalSystem{Name: n, Provenance: domain.Inferred}
			for v := range via {
				es.Via = append(es.Via, v)
			}
			sort.Strings(es.Via)
			u.ExternalSystems = append(u.ExternalSystems, es)
		}
		stores := map[string]bool{}
		for _, d := range u.Deployments {
			for _, n := range d.DataStores {
				stores[n] = true
			}
		}
		for n := range stores {
			u.DataStores = append(u.DataStores, Resource{n, domain.Inferred})
		}
		sort.Slice(u.PublishesConsumes, func(i, j int) bool { return u.PublishesConsumes[i].Name < u.PublishesConsumes[j].Name })
		sort.Slice(u.DataStores, func(i, j int) bool { return u.DataStores[i].Name < u.DataStores[j].Name })
		sort.Strings(u.InfraUses)
		sort.Slice(u.ExternalSystems, func(i, j int) bool { return u.ExternalSystems[i].Name < u.ExternalSystems[j].Name })
		sort.Slice(u.DependsOn, func(i, j int) bool {
			return u.DependsOn[i].To+"@"+domain.UnitKey(u.DependsOn[i].Pin) < u.DependsOn[j].To+"@"+domain.UnitKey(u.DependsOn[j].Pin)
		})
		sort.Slice(u.ExternalLibraries, func(i, j int) bool {
			a, b := u.ExternalLibraries[i], u.ExternalLibraries[j]
			if ka, kb := a.Name+"@"+a.Pin, b.Name+"@"+b.Pin; ka != kb {
				return ka < kb
			}
			if a.Component != b.Component { // a total order, so map iteration never decides it
				return a.Component < b.Component
			}
			return !a.PinUnresolved && b.PinUnresolved
		})
		sort.Slice(u.UnresolvedUses, func(i, j int) bool {
			a, b := u.UnresolvedUses[i], u.UnresolvedUses[j]
			return a.Name+"@"+a.Pin+"@"+a.Kind < b.Name+"@"+b.Pin+"@"+b.Kind
		})
	}
	linkUnits(units)
	for i := range units {
		units[i].Fingerprint = fingerprint(units[i])
	}
	return units
}

// linkUnits derives the relationships that need every Unit: Wraps (a Library unit whose Calls reach a Unit's API),
// and Shares data store (Units linked to the same store by one deployment file).
func linkUnits(units []MapUnit) {
	idx := map[domain.UnitKey]*MapUnit{}
	type store struct{ repo, file, name string }
	users := map[store][]domain.UnitKey{}
	for i := range units {
		u := &units[i]
		idx[u.Key] = u
		for _, d := range u.Deployments {
			for _, n := range d.DataStores {
				k := store{string(d.Source.Repository), d.Source.Location, n}
				if !slices.Contains(users[k], u.Key) {
					users[k] = append(users[k], u.Key)
				}
			}
		}
	}
	for i := range units {
		u := &units[i]
		if u.Kind == domain.Library {
			wraps := map[domain.UnitKey]domain.Provenance{}
			for _, c := range u.Calls {
				if p, ok := wraps[c.To]; !ok || c.Provenance == domain.Extracted && p != domain.Extracted {
					wraps[c.To] = c.Provenance
				}
			}
			for to, p := range wraps {
				u.Wraps = append(u.Wraps, Wrap{to, p})
				idx[to].WrappedBy = append(idx[to].WrappedBy, u.Key)
			}
			sort.Slice(u.Wraps, func(i, j int) bool { return u.Wraps[i].To < u.Wraps[j].To })
		}
		shared := map[string]map[domain.UnitKey]bool{}
		for k, us := range users {
			if !slices.Contains(us, u.Key) {
				continue
			}
			for _, o := range us {
				if o == u.Key {
					continue
				}
				if shared[k.name] == nil {
					shared[k.name] = map[domain.UnitKey]bool{}
				}
				shared[k.name][o] = true
			}
		}
		for n, with := range shared {
			s := SharedStore{Name: n, Provenance: domain.Inferred}
			for o := range with {
				s.With = append(s.With, o)
			}
			slices.Sort(s.With)
			u.SharesDataStore = append(u.SharesDataStore, s)
		}
		sort.Slice(u.SharesDataStore, func(i, j int) bool { return u.SharesDataStore[i].Name < u.SharesDataStore[j].Name })
	}
	for i := range units {
		slices.Sort(units[i].WrappedBy)
	}
}

// messagingTokens are env var name segments that point at a message broker.
var messagingTokens = map[string]bool{"kafka": true, "rabbit": true, "rabbitmq": true, "amqp": true, "nats": true,
	"pulsar": true, "mqtt": true, "sns": true, "sqs": true, "pubsub": true, "jetstream": true}

func hasToken(name string, tokens map[string]bool) bool {
	for _, seg := range strings.Split(strings.ToLower(name), "_") {
		if tokens[seg] {
			return true
		}
	}
	return false
}

var urlWords = map[string]bool{"url": true, "uri": true, "host": true, "endpoint": true, "api": true, "base": true, "service": true, "svc": true}

// systemName names the External system a use points at: STRIPE_API_URL and api.stripe.com are both "stripe".
// shortcut: for hosts it takes the label before the last one, so two-level suffixes like co.uk name the wrong label.
func systemName(use domain.InterfaceUse) string {
	if use.Kind == domain.HostUse {
		if ls := strings.Split(use.Name, "."); len(ls) >= 2 {
			return ls[len(ls)-2]
		}
		return use.Name
	}
	segs := strings.Split(strings.ToLower(use.Name), "_")
	for len(segs) > 1 && urlWords[segs[len(segs)-1]] {
		segs = segs[:len(segs)-1]
	}
	return strings.Join(segs, "-")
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

// srcBefore orders sources by file then line, so the Source a merged Message type keeps does not depend on fact order.
func srcBefore(a, b domain.Source) bool {
	if a.Location != b.Location {
		return a.Location < b.Location
	}
	return a.Line < b.Line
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

// schemaProvider finds the one GraphQL Interface whose schema file path ends with the schema name a codegen config
// states, on a path-segment boundary. Zero matches, or more than one, is not found: the use is never guessed.
func schemaProvider(units []MapUnit, name string) (domain.UnitKey, string, bool) {
	type match struct {
		to    domain.UnitKey
		iface string
	}
	seen := map[match]bool{}
	for _, u := range units {
		for _, f := range u.Facts {
			for _, in := range f.Provides {
				if in.Kind == domain.GraphQL && schemaMatches(in.Name, f.Source.Repository, name) {
					seen[match{u.Key, in.Name}] = true
				}
			}
		}
	}
	for m := range seen {
		if len(seen) == 1 {
			return m.to, m.iface, true
		}
	}
	return "", "", false
}

// schemaMatches reports whether a schema name a config states reaches the Interface path of a provider Repository.
func schemaMatches(iface string, repo domain.RepositoryName, name string) bool {
	if name == iface || strings.HasSuffix(iface, "/"+name) {
		return true
	}
	prefix, ok := strings.CutSuffix(name, "/"+iface)
	return ok && prefix != "" && path.Base(prefix) == path.Base(string(repo))
}

// promoteConsumed turns a Component that publishes a package another Repository depends on into its own Library
// unit, so a Client library stays a Unit and see-through keeps working (ADR-0018). The decision needs every
// Repository's facts, so it lives here and not in an Extractor. The Component's package Interface, Dependencies and
// Entry points move with it; a Unit that publishes a package itself is left alone. The promoted key also leaves the
// Components of every other fact of the parent Unit (an inferred Domain, a Descriptor), so it is not a Component of
// two Units. The result depends only on the set of facts, not on their order.
func promoteConsumed(facts []domain.UnitFact) []domain.UnitFact {
	users := map[string]map[domain.RepositoryName]bool{}
	for _, f := range facts {
		for _, d := range f.Dependencies {
			if users[d.Name] == nil {
				users[d.Name] = map[domain.RepositoryName]bool{}
			}
			users[d.Name][d.Source.Repository] = true
		}
	}
	consumed := func(f domain.UnitFact, in domain.Interface) bool {
		if in.Kind != domain.Package || in.Component == "" {
			return false
		}
		for r := range users[in.Name] {
			if r != f.Source.Repository {
				return true
			}
		}
		return false
	}
	var out, promoted []domain.UnitFact
	left := map[domain.UnitKey]map[domain.ComponentKey]bool{}
	for _, f := range facts {
		moved := map[domain.ComponentKey]domain.Interface{}
		for _, in := range f.Provides {
			if consumed(f, in) {
				moved[in.Component] = in
			}
		}
		if len(moved) == 0 || f.Removed {
			out = append(out, f)
			continue
		}
		f.Provides = slices.DeleteFunc(slices.Clone(f.Provides), func(in domain.Interface) bool { return consumed(f, in) })
		f.Components = slices.Clone(f.Components)
		f.Dependencies = slices.Clone(f.Dependencies)
		f.EntryPoints = slices.Clone(f.EntryPoints)
		for _, comp := range slices.Clone(f.Components) {
			in, ok := moved[comp.Key]
			if !ok {
				continue
			}
			key, err := domain.UnitKeyFrom(string(comp.Key))
			if err != nil {
				continue
			}
			in.Component = ""
			p := domain.UnitFact{UnitKey: key, Path: path.Join(f.Path, comp.Path), DisplayName: comp.DisplayName, Kind: domain.Library,
				Provenance: comp.Provenance, Source: comp.Source, Domains: comp.Domains, Provides: []domain.Interface{in}}
			f.Components = slices.DeleteFunc(f.Components, func(c domain.Component) bool { return c.Key == comp.Key })
			if left[f.UnitKey] == nil {
				left[f.UnitKey] = map[domain.ComponentKey]bool{}
			}
			left[f.UnitKey][comp.Key] = true
			f.Dependencies = slices.DeleteFunc(f.Dependencies, func(d domain.Dependency) bool {
				if d.Component != comp.Key {
					return false
				}
				d.Component = ""
				p.Dependencies = append(p.Dependencies, d)
				return true
			})
			f.EntryPoints = slices.DeleteFunc(f.EntryPoints, func(e domain.EntryPoint) bool {
				if e.Component != comp.Key {
					return false
				}
				e.Component = ""
				p.EntryPoints = append(p.EntryPoints, e)
				return true
			})
			promoted = append(promoted, p)
		}
		out = append(out, f)
	}
	// A fact that did not publish the module (an inferred Domain, a Descriptor) may still name it as a Component,
	// which would bring it back into the Unit it left.
	for i := range out {
		gone := left[out[i].UnitKey]
		if len(gone) == 0 || !slices.ContainsFunc(out[i].Components, func(c domain.Component) bool { return gone[c.Key] }) {
			continue
		}
		out[i].Components = slices.DeleteFunc(slices.Clone(out[i].Components), func(c domain.Component) bool { return gone[c.Key] })
	}
	return append(out, promoted...)
}
