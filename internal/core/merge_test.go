package core_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

func unit(key domain.UnitKey, name string, comps []domain.Component, deps ...domain.Dependency) domain.UnitFact {
	return domain.UnitFact{UnitKey: key, DisplayName: name, Kind: domain.Library, Provenance: domain.Extracted, Components: comps, Dependencies: deps}
}

func TestInternalIsDecidedByPrefixOrGitOwner(t *testing.T) {
	c := core.Classifier{Prefixes: []string{"acme-"}, Owners: []domain.GitOwner{"github.com/acme", "gitlab.com/acme"}}
	for _, tc := range []struct {
		d    domain.Dependency
		want bool
	}{
		{domain.Dependency{Name: "acme-billing", Kind: domain.RegistryDependency}, true},
		{domain.Dependency{Name: "billing", Kind: domain.GitDependency, GitURL: "git@github.com:acme/billing.git"}, true},
		{domain.Dependency{Name: "serde", Kind: domain.GitDependency, GitURL: "https://github.com/serde-rs/serde"}, false},
		{domain.Dependency{Name: "acmeish", Kind: domain.GitDependency, GitURL: "https://github.com/acmeish/x"}, false},
		{domain.Dependency{Name: "x", Kind: domain.GitDependency, GitURL: "https://github.com/acme-labs/x"}, false},
		{domain.Dependency{Name: "x", Kind: domain.GitDependency, GitURL: "https://gitlab.com/acme/platform/x.git"}, true},
		{domain.Dependency{Name: "serde", Kind: domain.RegistryDependency}, false},
	} {
		if got := c.Internal(tc.d); got != tc.want {
			t.Errorf("%+v: got %v", tc.d, got)
		}
	}
}

func TestMergeResolvesExternalAndUnresolvedAndComponentProviders(t *testing.T) {
	git := func(name, pin string) domain.Dependency {
		return domain.Dependency{Name: name, Kind: domain.GitDependency, GitURL: "git@github.com:acme/" + name + ".git", Pin: pin}
	}
	got := core.MergeFacts([]domain.UnitFact{
		unit("acme/orders", "orders", nil, git("billing-client", "v1.0.0"), git("ghost", "v2"),
			domain.Dependency{Name: "serde", Kind: domain.RegistryDependency, Pin: "1.0"}, git("orders", "v0")),
		unit("acme/billing", "billing", []domain.Component{{Key: "acme/billing/crates/billing-client", Path: "crates/billing-client", DisplayName: "billing-client"}}),
	}, core.Classifier{Owners: []domain.GitOwner{"github.com/acme"}})
	var o core.MapUnit
	for _, u := range got {
		if u.Key == "acme/orders" {
			o = u
		}
	}
	if !reflect.DeepEqual(o.DependsOn, []core.DependsOn{{To: "acme/billing", Pin: "v1.0.0"}}) ||
		!reflect.DeepEqual(o.ExternalLibraries, []core.ExternalLibrary{{Name: "serde", Pin: "1.0"}}) ||
		!reflect.DeepEqual(o.UnresolvedUses, []core.UnresolvedUse{{Name: "ghost", Pin: "v2"}}) {
		t.Fatalf("%+v", o)
	}
}

func fact(key domain.UnitKey, p domain.Provenance, extractor, name string, kind domain.UnitKind) domain.UnitFact {
	return domain.UnitFact{UnitKey: key, DisplayName: name, Kind: kind, Provenance: p, Source: domain.Source{Repository: "acme/r", Extractor: extractor}}
}

func only(t *testing.T, us []core.MapUnit) core.MapUnit {
	t.Helper()
	if len(us) != 1 {
		t.Fatalf("%+v", us)
	}
	return us[0]
}

func TestPrecedenceHoldsPerFieldDescriptorThenExtractedThenInferred(t *testing.T) {
	desc := fact("acme/r", domain.Descriptor, "descriptor", "Nice name", "")
	desc.Owner = "team-d"
	ext := fact("acme/r", domain.Extracted, "cargo", "crate", domain.Library)
	ext.Owner = "team-c"
	inf := fact("acme/r", domain.Inferred, "heur", "guess", domain.Tool)
	inf.Owner = "team-i"
	u := only(t, core.MergeFacts([]domain.UnitFact{inf, ext, desc}, core.Classifier{}))
	if u.DisplayName != "Nice name" || u.Kind != domain.Library || u.Owner != "team-d" || len(u.Conflicts) != 0 {
		t.Fatalf("%+v", u)
	}
	ext.Owner = ""
	if u := only(t, core.MergeFacts([]domain.UnitFact{inf, ext}, core.Classifier{})); u.Kind != domain.Library || u.Owner != "team-i" {
		t.Fatalf("%+v", u)
	}
	if u := only(t, core.MergeFacts([]domain.UnitFact{fact("acme/r", domain.Extracted, "cargo", "crate", domain.Library)}, core.Classifier{})); u.Owner != "" {
		t.Fatalf("%+v", u)
	}
}

func TestExtractorsDisagreeingIsFlaggedUnlessDescriptorSettlesIt(t *testing.T) {
	a := fact("acme/r", domain.Extracted, "cargo", "crate", domain.Library)
	b := fact("acme/r", domain.Extracted, "docker", "crate", domain.Service)
	u := only(t, core.MergeFacts([]domain.UnitFact{a, b}, core.Classifier{}))
	want := core.Conflict{Field: "kind", Chosen: "Library", Claims: []core.Claim{{Value: "Library", Extractor: "cargo"}, {Value: "Service", Extractor: "docker"}}}
	if !reflect.DeepEqual(u.Conflicts, []core.Conflict{want}) {
		t.Fatalf("%+v", u.Conflicts)
	}
	d := fact("acme/r", domain.Descriptor, "descriptor", "", domain.Service)
	if u := only(t, core.MergeFacts([]domain.UnitFact{a, b, d}, core.Classifier{})); u.Kind != domain.Service || len(u.Conflicts) != 0 {
		t.Fatalf("%+v", u)
	}
	// An Inferred value never conflicts with an Extracted one: precedence settles it.
	i := fact("acme/r", domain.Inferred, "heur", "crate", domain.Tool)
	if u := only(t, core.MergeFacts([]domain.UnitFact{a, i}, core.Classifier{})); len(u.Conflicts) != 0 {
		t.Fatalf("%+v", u)
	}
}

func TestDeploySignalSettlesKindButKeepsExtractorConflict(t *testing.T) {
	lib := fact("acme/r", domain.Extracted, "cargo", "crate", domain.Library)
	svc := fact("acme/r", domain.Extracted, "dockerfile", "crate", domain.Service)
	u := only(t, core.MergeFacts([]domain.UnitFact{lib, svc}, core.Classifier{}))
	if u.Kind != domain.Service {
		t.Fatalf("kind %s", u.Kind)
	}
	// The Dockerfile settles the kind, but cargo-vs-dockerfile stays flagged as a Conflict.
	want := core.Conflict{Field: "kind", Chosen: "Service", Claims: []core.Claim{
		{Value: "Library", Extractor: "cargo"}, {Value: "Service", Extractor: "dockerfile"}}}
	if !reflect.DeepEqual(u.Conflicts, []core.Conflict{want}) {
		t.Fatalf("%+v", u.Conflicts)
	}
}

func TestDescriptorAddsRenamesAndRemovesUnitsAndComponents(t *testing.T) {
	comp := func(p domain.Provenance, k, name string, removed bool) domain.Component {
		return domain.Component{Key: domain.ComponentKey("acme/r/" + k), Path: k, DisplayName: name, Provenance: p, Removed: removed}
	}
	ext := fact("acme/r", domain.Extracted, "cargo", "crate", domain.Library)
	ext.Components = []domain.Component{comp(domain.Extracted, "a", "a", false), comp(domain.Extracted, "b", "b", false)}
	d := fact("acme/r", domain.Descriptor, "descriptor", "", "")
	d.Components = []domain.Component{comp(domain.Descriptor, "a", "Alpha", false), comp(domain.Descriptor, "b", "", true), comp(domain.Descriptor, "c", "", false)}
	d.Components[0].Domains = []string{"Payments"}
	gone := fact("acme/gone", domain.Extracted, "cargo", "gone", domain.Library)
	gone2 := fact("acme/gone", domain.Descriptor, "descriptor", "", "")
	gone2.Removed = true
	added := fact("acme/new", domain.Descriptor, "descriptor", "New", domain.App)
	us := core.MergeFacts([]domain.UnitFact{ext, d, gone, gone2, added}, core.Classifier{})
	if len(us) != 2 || us[0].Key != "acme/new" || us[0].Kind != domain.App {
		t.Fatalf("%+v", us)
	}
	var names []string
	for _, c := range us[1].Components {
		names = append(names, c.DisplayName)
	}
	if !reflect.DeepEqual(names, []string{"Alpha", "c"}) || !reflect.DeepEqual(us[1].Components[0].Domains, []string{"Payments"}) {
		t.Fatalf("%+v", us[1].Components)
	}
}

func TestHTTPUsesMatchedByContractThenNameElseUnresolved(t *testing.T) {
	src := func(r domain.RepositoryName) domain.Source { return domain.Source{Repository: r} }
	billing := domain.UnitFact{UnitKey: "acme/billing", DisplayName: "billing-core", Provenance: domain.Extracted, Source: src("acme/billing"),
		Provides: []domain.Interface{{Kind: domain.HTTP, Name: "Billing API", BaseHosts: []domain.Host{"pay.acme.io"}}}}
	orders := domain.UnitFact{UnitKey: "acme/orders", DisplayName: "orders", Provenance: domain.Extracted, Source: src("acme/orders"),
		Uses: []domain.InterfaceUse{
			{Kind: domain.HostUse, Name: "pay.acme.io"},
			{Kind: domain.EnvVarUse, Name: "BILLING_SERVICE_URL"},
			{Kind: domain.EnvVarUse, Name: "ACME_SHIPPING_URL"},
			{Kind: domain.EnvVarUse, Name: "STRIPE_API_URL"},
			{Kind: domain.HostUse, Name: "api.stripe.com"},
			{Kind: domain.HostUse, Name: "warehouse.svc"},
			{Kind: domain.InfraVarUse, Name: "DATABASE_URL"},
			{Kind: domain.InfraVarUse, Name: "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"},
		}}
	got := core.MergeFacts([]domain.UnitFact{billing, orders}, core.Classifier{Prefixes: []string{"acme-"}})
	o := got[1]
	want := []core.Call{
		{To: "acme/billing", Via: "BILLING_SERVICE_URL", Provenance: domain.Inferred},
		{To: "acme/billing", Via: "pay.acme.io", Provenance: domain.Extracted},
	}
	// Only uses that look Internal stay Unresolved: ACME_SHIPPING_URL by prefix, warehouse.svc by host pattern.
	// STRIPE_API_URL and api.stripe.com match nothing and are External systems, recorded by name.
	unresolved := []core.UnresolvedUse{{Name: "ACME_SHIPPING_URL"}, {Name: "warehouse.svc"}}
	if !reflect.DeepEqual(o.Calls, want) || !reflect.DeepEqual(o.UnresolvedUses, unresolved) || len(got[0].Interfaces) != 1 {
		t.Fatalf("%+v", o)
	}
	if !reflect.DeepEqual(o.ExternalSystems, []core.ExternalSystem{{Name: "stripe", Via: []string{"STRIPE_API_URL", "api.stripe.com"}, Provenance: domain.Inferred}}) {
		t.Fatalf("%+v", o.ExternalSystems)
	}
	// Infra and data-store env vars are kept apart from service-to-service uses.
	if !reflect.DeepEqual(o.InfraUses, []string{"DATABASE_URL", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"}) {
		t.Fatalf("%+v", o.InfraUses)
	}
}

func TestPackageInterfaceResolvesDependencyByPublishedName(t *testing.T) {
	src := func(r domain.RepositoryName) domain.Source { return domain.Source{Repository: r} }
	provider := domain.UnitFact{UnitKey: "acme/lib", DisplayName: "Internal lib", Provenance: domain.Extracted, Source: src("acme/lib"),
		Provides: []domain.Interface{{Kind: domain.Package, Name: "billing-client", Provenance: domain.Extracted, Source: src("acme/lib")}}}
	consumer := domain.UnitFact{UnitKey: "acme/orders", DisplayName: "orders", Provenance: domain.Extracted, Source: src("acme/orders"),
		Dependencies: []domain.Dependency{
			{Name: "billing-client", Kind: domain.GitDependency, GitURL: "git@github.com:acme/billing-client.git", Pin: "v1.2.0"},
			{Name: "serde", Kind: domain.RegistryDependency, Pin: "1.0"},
		}}
	got := core.MergeFacts([]domain.UnitFact{provider, consumer}, core.Classifier{Owners: []domain.GitOwner{"github.com/acme"}})
	o := got[1]
	if !reflect.DeepEqual(o.DependsOn, []core.DependsOn{{To: "acme/lib", Pin: "v1.2.0"}}) ||
		!reflect.DeepEqual(o.ExternalLibraries, []core.ExternalLibrary{{Name: "serde", Pin: "1.0"}}) {
		t.Fatalf("%+v", o)
	}
}

func TestInternalNameNormalisesEnvVarAndHostNames(t *testing.T) {
	c := core.Classifier{Prefixes: []string{"acme-"}, Owners: []domain.GitOwner{"github.com/acme"}}
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"ACME_BILLING_URL", true},
		{"acme-billing", true},
		{"BILLING_ACME_URL", false}, // the token must lead the name
		{"STRIPE_API_URL", false},
		{"ACME2_URL", false}, // a prefix must not match a longer token
	} {
		if got := c.InternalName(tc.name); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
}

func TestInternalNameReadsEachProfileOwnersFirstNamespaceSegment(t *testing.T) {
	// An owners-only Workspace: no prefixes, so only the owners' tokens make a name Internal.
	w := core.Workspace{Profiles: []core.WorkspaceProfile{
		{Name: "main", Owners: []domain.GitOwner{"github.com/acme"}},
		{Name: "platform", Owners: []domain.GitOwner{"gitlab.com/globex/platform"}},
	}}
	c := w.Classifier()
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"ACME_BILLING_URL", true},
		{"globex-ledger", true}, // gitlab.com/globex/platform gives the token globex
		{"PLATFORM_URL", false}, // only the first namespace segment is a token
		{"GITHUB_TOKEN", false}, // the host is not a token
		{"STRIPE_API_URL", false},
	} {
		if got := c.InternalName(tc.name); got != tc.want {
			t.Errorf("Workspace{owners only}.Classifier().InternalName(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestEntryPointsMergeDedupesAndSorts(t *testing.T) {
	ep := func(component domain.ComponentKey, kind domain.EntryPointKind, name, extractor, loc string) domain.EntryPoint {
		return domain.EntryPoint{Component: component, Kind: kind, Name: name,
			Source: domain.Source{Repository: "acme/r", Extractor: extractor, Location: loc}}
	}
	desc := fact("acme/r", domain.Descriptor, "descriptor", "svc", domain.Service)
	desc.EntryPoints = []domain.EntryPoint{ep("", domain.RouteEntry, "GET /orders", "descriptor", ".atlas.yaml")}
	ext := fact("acme/r", domain.Extracted, "openapi", "svc", domain.Service)
	ext.EntryPoints = []domain.EntryPoint{
		ep("", domain.RouteEntry, "GET /orders", "openapi", "openapi.yaml"), // same entry point, lower precedence: dropped
		ep("", domain.CommandEntry, "orders sync", "cargo", "Cargo.toml"),
		ep("acme/r/crates/orders", domain.HandlerEntry, "OrderHandler", "cargo", "crates/orders/src/lib.rs"),
	}
	u := only(t, core.MergeFacts([]domain.UnitFact{ext, desc}, core.Classifier{}))
	want := []domain.EntryPoint{
		ep("", domain.CommandEntry, "orders sync", "cargo", "Cargo.toml"),
		ep("", domain.RouteEntry, "GET /orders", "descriptor", ".atlas.yaml"),
		ep("acme/r/crates/orders", domain.HandlerEntry, "OrderHandler", "cargo", "crates/orders/src/lib.rs"),
	}
	if !reflect.DeepEqual(u.EntryPoints, want) {
		t.Fatalf("%+v", u.EntryPoints)
	}
}

func TestRelationshipsFromDeploymentsExternalSystemsAndClientLibraries(t *testing.T) {
	src := func(r domain.RepositoryName) domain.Source {
		return domain.Source{Repository: r, Location: "deploy/compose.yml"}
	}
	dep := func(r domain.RepositoryName, k domain.UnitKey, stores, topics []string) []domain.Deployment {
		return []domain.Deployment{{Tool: "Docker Compose", Unit: k, DataStores: stores, Topics: topics, Source: src(r)}}
	}
	api := domain.UnitFact{UnitKey: "acme/api", DisplayName: "api", Kind: domain.Service, Provenance: domain.Extracted, Source: src("acme"),
		Deployments: dep("acme", "acme/api", []string{"db"}, []string{"bus"}),
		Provides:    []domain.Interface{{Kind: domain.HTTP, Name: "Api", BaseHosts: []domain.Host{"api.acme.io"}}},
		Uses: []domain.InterfaceUse{{Kind: domain.EnvVarUse, Name: "STRIPE_API_URL"}, {Kind: domain.HostUse, Name: "api.stripe.com"},
			{Kind: domain.InfraVarUse, Name: "KAFKA_BROKERS"}}}
	worker := domain.UnitFact{UnitKey: "acme/worker", DisplayName: "worker", Kind: domain.Tool, Provenance: domain.Extracted, Source: src("acme"),
		Deployments: dep("acme", "acme/worker", []string{"db"}, nil)}
	client := domain.UnitFact{UnitKey: "acme/api-client", DisplayName: "api-client", Kind: domain.Library, Provenance: domain.Extracted, Source: src("acme-client"),
		Uses: []domain.InterfaceUse{{Kind: domain.HostUse, Name: "api.acme.io"}}}
	got := core.MergeFacts([]domain.UnitFact{api, worker, client}, core.Classifier{})
	by := map[domain.UnitKey]core.MapUnit{}
	for _, u := range got {
		by[u.Key] = u
	}
	a, w, c := by["acme/api"], by["acme/worker"], by["acme/api-client"]
	if !reflect.DeepEqual(a.SharesDataStore, []core.SharedStore{{Name: "db", With: []domain.UnitKey{"acme/worker"}, Provenance: domain.Inferred}}) ||
		!reflect.DeepEqual(w.SharesDataStore[0].With, []domain.UnitKey{"acme/api"}) {
		t.Fatalf("shares %+v / %+v", a.SharesDataStore, w.SharesDataStore)
	}
	if len(a.PublishesConsumes) != 0 {
		t.Fatalf("a Deployment's Topics carry no direction and must create no Publishes / Consumes, got %+v", a.PublishesConsumes)
	}
	if !reflect.DeepEqual(a.Deployments[0].Topics, []string{"bus"}) {
		t.Fatalf("the Deployment fact keeps its Topics, got %+v", a.Deployments)
	}
	if len(a.ExternalSystems) != 1 || a.ExternalSystems[0].Name != "stripe" || !reflect.DeepEqual(a.ExternalSystems[0].Via, []string{"STRIPE_API_URL", "api.stripe.com"}) {
		t.Fatalf("external %+v", a.ExternalSystems)
	}
	if !reflect.DeepEqual(c.Wraps, []core.Wrap{{To: "acme/api", Provenance: domain.Extracted}}) || !reflect.DeepEqual(a.WrappedBy, []domain.UnitKey{"acme/api-client"}) {
		t.Fatalf("wraps %+v / %+v", c.Wraps, a.WrappedBy)
	}
}

func TestExternalSystemReadsOlderStringFormat(t *testing.T) {
	var u core.MapUnit
	if err := json.Unmarshal([]byte(`{"externalSystems":["api.stripe.com"]}`), &u); err != nil || u.ExternalSystems[0].Name != "api.stripe.com" {
		t.Fatal(err, u.ExternalSystems)
	}
}

// gRPC and GraphQL Interfaces are listed on their Unit and never resolve host or name based Calls.
func TestMergeKeepsGRPCAndGraphQLInterfacesOutOfRelationships(t *testing.T) {
	prov := fact("acme/orders", domain.Extracted, "grpc", "orders", domain.Service)
	prov.Provides = []domain.Interface{
		{Kind: domain.GRPC, Name: "orders.v1.OrderService", BaseHosts: []domain.Host{"orders.internal"}, Provenance: domain.Extracted},
		{Kind: domain.GraphQL, Name: "schema.graphql", Provenance: domain.Extracted},
	}
	prov.EntryPoints = []domain.EntryPoint{{Kind: domain.OperationEntry, Name: "orders.v1.OrderService/Create",
		Interface: &domain.InterfaceRef{Kind: domain.GRPC, Name: "orders.v1.OrderService"}}}
	caller := fact("acme/web", domain.Extracted, "httpuse", "web", domain.App)
	caller.Uses = []domain.InterfaceUse{{Kind: domain.HostUse, Name: "orders.internal"}}
	got := core.MergeFacts([]domain.UnitFact{prov, caller}, core.Classifier{})
	for _, u := range got {
		switch u.Key {
		case "acme/orders":
			if len(u.Interfaces) != 2 || len(u.EntryPoints) != 1 {
				t.Errorf("orders: %+v", u)
			}
		case "acme/web":
			if len(u.Calls) != 0 {
				t.Errorf("web called a non-HTTP Interface: %+v", u.Calls)
			}
		}
	}
}

// A broker image in compose or a broker env var names no Topic and no direction: it is a Deployment fact only.
func TestBrokerLevelHintsAreDeploymentFactsOnly(t *testing.T) {
	src := domain.Source{Repository: "acme", Location: "deploy/compose.yml"}
	envSrc := domain.Source{Repository: "acme", Location: "api/app.yml"}
	api := domain.UnitFact{UnitKey: "acme/api", DisplayName: "api", Kind: domain.Service, Provenance: domain.Extracted, Source: src,
		Deployments: []domain.Deployment{{Tool: "Docker Compose", Unit: "acme/api", Topics: []string{"bus"}, BrokerLevel: true, Source: src}},
		Uses: []domain.InterfaceUse{{Kind: domain.InfraVarUse, Name: "KAFKA_BOOTSTRAP_HOST", Source: envSrc},
			{Kind: domain.InfraVarUse, Name: "DATABASE_URL", Source: envSrc}}}
	got := core.MergeFacts([]domain.UnitFact{api}, core.Classifier{})
	if len(got) != 1 || len(got[0].PublishesConsumes) != 0 {
		t.Fatalf("publishes/consumes %+v", got)
	}
	want := []domain.Deployment{
		{Tool: "Docker Compose", Unit: "acme/api", Topics: []string{"bus"}, BrokerLevel: true, Source: src},
		{Tool: "Environment variable", Unit: "acme/api", Topics: []string{"KAFKA_BOOTSTRAP_HOST"}, BrokerLevel: true, Source: envSrc},
	}
	if !reflect.DeepEqual(got[0].Deployments, want) {
		t.Fatalf("deployments %+v", got[0].Deployments)
	}
}

func TestExternalLibrariesEqualButForPinUnresolvedListResolvedFirst(t *testing.T) {
	// Pin "" with PinUnresolved false (no inherited Pin) and Pin "" with PinUnresolved true (inherited, source outside the
	// Workspace) share Name, Pin and Component; only the flag tells them apart. Map iteration must never decide their order.
	resolved := domain.Dependency{Name: "serde", Kind: domain.RegistryDependency}
	unresolved := domain.Dependency{Name: "serde", Kind: domain.RegistryDependency, PinScope: "acme/orders"}
	want := []core.ExternalLibrary{{Name: "serde"}, {Name: "serde", PinUnresolved: true}}
	for i := 0; i < 50; i++ {
		got := only(t, core.MergeFacts([]domain.UnitFact{unit("acme/orders", "orders", nil, unresolved, resolved)}, core.Classifier{Owners: []domain.GitOwner{"github.com/acme"}}))
		if !reflect.DeepEqual(got.ExternalLibraries, want) {
			t.Fatalf("run %d: %+v", i, got.ExternalLibraries)
		}
	}
}
