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

func TestHTTPUsesMatchedByContractThenNameElseUnresolved(t *testing.T) {
	src := func(r domain.RepositoryName) domain.Source { return domain.Source{Repository: r} }
	billing := domain.UnitFact{UnitKey: "acme/billing", DisplayName: "billing-core", Provenance: domain.Extracted, Source: src("acme/billing"),
		Provides: []domain.Interface{{Kind: domain.HTTP, Name: "Billing API", BaseHosts: []domain.Host{"pay.acme.io"}}}}
	orders := domain.UnitFact{UnitKey: "acme/orders", DisplayName: "orders", Provenance: domain.Extracted, Source: src("acme/orders"),
		Uses: []domain.InterfaceUse{
			{Kind: domain.HostUse, Name: "pay.acme.io"},
			{Kind: domain.EnvVarUse, Name: "BILLING_SERVICE_URL"},
			{Kind: domain.EnvVarUse, Name: "SHIPPING_URL"},
			{Kind: domain.HostUse, Name: "api.stripe.com"},
		}}
	got := core.MergeFacts([]domain.UnitFact{billing, orders}, core.Classifier{})
	o := got[1]
	want := []core.Call{
		{To: "acme/billing", Via: "BILLING_SERVICE_URL", Provenance: domain.Inferred},
		{To: "acme/billing", Via: "pay.acme.io", Provenance: domain.Extracted},
	}
	if !reflect.DeepEqual(o.Calls, want) || len(o.UnresolvedUses) != 1 || o.UnresolvedUses[0].Name != "SHIPPING_URL" || len(got[0].Interfaces) != 1 {
		t.Fatalf("%+v", o)
	}
}
