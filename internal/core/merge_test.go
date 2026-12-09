package core_test

import (
	"reflect"
	"testing"

	"github.com/apoema/atlas/internal/core"
	"github.com/apoema/atlas/internal/domain"
)

func unit(key domain.UnitKey, name string, comps []domain.Component, deps ...domain.Dependency) domain.UnitFact {
	return domain.UnitFact{UnitKey: key, DisplayName: name, Kind: domain.Library, Provenance: domain.Extracted, Components: comps, Dependencies: deps}
}

func TestInternalIsDecidedByPrefixOrGitOrg(t *testing.T) {
	c := core.Classifier{Prefixes: []string{"acme-"}, Orgs: []string{"acme"}}
	for _, tc := range []struct {
		d    domain.Dependency
		want bool
	}{
		{domain.Dependency{Name: "acme-billing", Kind: domain.RegistryDependency}, true},
		{domain.Dependency{Name: "billing", Kind: domain.GitDependency, GitURL: "git@github.com:acme/billing.git"}, true},
		{domain.Dependency{Name: "serde", Kind: domain.GitDependency, GitURL: "https://github.com/serde-rs/serde"}, false},
		{domain.Dependency{Name: "acmeish", Kind: domain.GitDependency, GitURL: "https://github.com/acmeish/x"}, false},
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
	}, core.Classifier{Orgs: []string{"acme"}})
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
	// Only uses that look Internal stay Unresolved: ACME_SHIPPING_URL by prefix, warehouse.svc by host pattern;
	// STRIPE_API_URL and api.stripe.com are External and dropped.
	unresolved := []core.UnresolvedUse{{Name: "ACME_SHIPPING_URL"}, {Name: "warehouse.svc"}}
	if !reflect.DeepEqual(o.Calls, want) || !reflect.DeepEqual(o.UnresolvedUses, unresolved) || len(got[0].Interfaces) != 1 {
		t.Fatalf("%+v", o)
	}
	// Infra and data-store env vars are kept apart from service-to-service uses.
	if !reflect.DeepEqual(o.InfraUses, []string{"DATABASE_URL", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"}) {
		t.Fatalf("%+v", o.InfraUses)
	}
}

func TestInternalNameNormalisesEnvVarAndHostNames(t *testing.T) {
	c := core.Classifier{Prefixes: []string{"acme-"}, Orgs: []string{"acme"}}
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

func deployFact(key domain.UnitKey, p domain.Provenance, tool string, topics, stores []string) domain.UnitFact {
	f := fact(key, p, "k8s", "svc-"+string(key), domain.Service)
	f.Deployments = []domain.Deployment{{Tool: tool, Unit: key, Topics: topics, DataStores: stores,
		Source: domain.Source{Repository: "acme/r", Extractor: "k8s"}}}
	return f
}

func TestSharedTopicAndDataStoreBecomeSymmetricRelationships(t *testing.T) {
	got := core.MergeFacts([]domain.UnitFact{
		deployFact("acme/orders", domain.Extracted, "kubernetes", []string{"orders.events"}, []string{"orders-db"}),
		deployFact("acme/notify", domain.Extracted, "kubernetes", []string{"orders.events"}, []string{"orders-db"}),
		deployFact("acme/billing", domain.Extracted, "kubernetes", []string{"billing.events"}, []string{"billing-db"}),
	}, core.Classifier{})
	byKey := map[domain.UnitKey]core.MapUnit{}
	for _, u := range got {
		byKey[u.Key] = u
	}
	wantTopic := []core.TopicLink{{To: "acme/notify", Topic: "orders.events", Provenance: domain.Extracted}}
	wantStore := []core.DataStoreLink{{To: "acme/notify", Store: "orders-db", Provenance: domain.Extracted}}
	if o := byKey["acme/orders"]; !reflect.DeepEqual(o.PublishesConsumes, wantTopic) ||
		!reflect.DeepEqual(o.SharedDataStores, wantStore) {
		t.Fatalf("orders: %+v %+v", o.PublishesConsumes, o.SharedDataStores)
	}
	wantTopic[0].To = "acme/orders"
	wantStore[0].To = "acme/orders"
	if n := byKey["acme/notify"]; !reflect.DeepEqual(n.PublishesConsumes, wantTopic) ||
		!reflect.DeepEqual(n.SharedDataStores, wantStore) {
		t.Fatalf("notify: %+v %+v", n.PublishesConsumes, n.SharedDataStores)
	}
	if b := byKey["acme/billing"]; len(b.PublishesConsumes) != 0 || len(b.SharedDataStores) != 0 {
		t.Fatalf("billing: %+v %+v", b.PublishesConsumes, b.SharedDataStores)
	}
}

func TestSharedNameLinkKeepsTheWeakerProvenance(t *testing.T) {
	got := core.MergeFacts([]domain.UnitFact{
		deployFact("acme/orders", domain.Descriptor, "kubernetes", []string{"orders.events"}, nil),
		deployFact("acme/notify", domain.Extracted, "kubernetes", []string{"orders.events"}, nil),
	}, core.Classifier{})
	var o core.MapUnit
	for _, u := range got {
		if u.Key == "acme/orders" {
			o = u
		}
	}
	want := []core.TopicLink{{To: "acme/notify", Topic: "orders.events", Provenance: domain.Extracted}}
	if !reflect.DeepEqual(o.PublishesConsumes, want) {
		t.Fatalf("%+v", o.PublishesConsumes)
	}
}
