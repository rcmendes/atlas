package core_test

import (
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

func graphqlProvider(unit, repo, file string) domain.UnitFact {
	src := domain.Source{Repository: domain.RepositoryName(repo), Extractor: "graphql", Location: file}
	return domain.UnitFact{UnitKey: domain.UnitKey(unit), DisplayName: unit, Kind: domain.Service, Provenance: domain.Extracted, Source: src,
		Provides: []domain.Interface{{Kind: domain.GraphQL, Name: file, Provenance: domain.Extracted, Source: src}}}
}

func graphqlClient(names ...string) domain.UnitFact {
	f := domain.UnitFact{UnitKey: "acme/web", DisplayName: "web", Kind: domain.Service, Provenance: domain.Extracted,
		Source: domain.Source{Repository: "acme/web", Extractor: "graphql"}}
	for _, n := range names {
		f.Uses = append(f.Uses, domain.InterfaceUse{Kind: domain.GraphQLSchemaUse, Name: n,
			Source: domain.Source{Repository: "acme/web", Extractor: "graphql", Location: "pom.xml"}})
	}
	return f
}

func unitOf(us []core.MapUnit, key string) core.MapUnit {
	for _, u := range us {
		if u.Key == domain.UnitKey(key) {
			return u
		}
	}
	return core.MapUnit{}
}

func TestGraphQLSchemaUseBecomesACallCarryingTheInterface(t *testing.T) {
	us := core.MergeFacts([]domain.UnitFact{
		graphqlProvider("acme/orders", "acme/orders", "api/src/main/resources/schema.graphqls"),
		graphqlClient("api/src/main/resources/schema.graphqls"),
	}, core.Classifier{})
	web := unitOf(us, "acme/web")
	want := []core.Call{{To: "acme/orders", Via: "api/src/main/resources/schema.graphqls", Provenance: domain.Extracted, Interface: "api/src/main/resources/schema.graphqls"}}
	if !reflect.DeepEqual(web.Calls, want) {
		t.Errorf("Calls = %+v, want %+v", web.Calls, want)
	}
	if len(web.UnresolvedUses) != 0 {
		t.Errorf("UnresolvedUses = %+v, want none", web.UnresolvedUses)
	}
}

func TestGraphQLSchemaUseMatchesByPathSuffix(t *testing.T) {
	us := core.MergeFacts([]domain.UnitFact{
		graphqlProvider("acme/orders", "acme/orders", "service/src/main/resources/schema.graphqls"),
		graphqlClient("src/main/resources/schema.graphqls"),
	}, core.Classifier{})
	if got := unitOf(us, "acme/web").Calls; len(got) != 1 || got[0].To != "acme/orders" || got[0].Interface != "service/src/main/resources/schema.graphqls" {
		t.Errorf("Calls = %+v", got)
	}
}

func TestGraphQLSchemaUseWithoutAProviderIsAnUnresolvedUse(t *testing.T) {
	us := core.MergeFacts([]domain.UnitFact{
		graphqlProvider("acme/orders", "acme/orders", "schema.graphqls"),
		graphqlClient("billing/schema.graphqls"),
	}, core.Classifier{})
	web := unitOf(us, "acme/web")
	if len(web.Calls) != 0 {
		t.Errorf("Calls = %+v, want none", web.Calls)
	}
	want := []core.UnresolvedUse{{Name: "billing/schema.graphqls", Kind: core.GraphQLSchemaKind}}
	if !reflect.DeepEqual(web.UnresolvedUses, want) {
		t.Errorf("UnresolvedUses = %+v, want %+v", web.UnresolvedUses, want)
	}
}

func TestAmbiguousGraphQLSchemaUseIsUnresolvedNotGuessed(t *testing.T) {
	us := core.MergeFacts([]domain.UnitFact{
		graphqlProvider("acme/orders", "acme/orders", "a/schema.graphqls"),
		graphqlProvider("acme/billing", "acme/billing", "b/schema.graphqls"),
		graphqlClient("schema.graphqls"),
	}, core.Classifier{})
	web := unitOf(us, "acme/web")
	if len(web.Calls) != 0 || len(web.UnresolvedUses) != 1 {
		t.Errorf("Calls = %+v, UnresolvedUses = %+v", web.Calls, web.UnresolvedUses)
	}
}

func TestGraphQLSchemaUseNamedWithTheProviderRepositoryFolderMatches(t *testing.T) {
	us := core.MergeFacts([]domain.UnitFact{
		graphqlProvider("acme/orders", "acme/orders", "src/main/resources/schema.graphqls"),
		graphqlClient("orders/src/main/resources/schema.graphqls"),
	}, core.Classifier{})
	web := unitOf(us, "acme/web")
	if len(web.Calls) != 1 || web.Calls[0].To != "acme/orders" || web.Calls[0].Interface != "src/main/resources/schema.graphqls" || len(web.UnresolvedUses) != 0 {
		t.Errorf("Calls = %+v, UnresolvedUses = %+v", web.Calls, web.UnresolvedUses)
	}
}

func TestGraphQLSchemaUseWithAnotherRepositoryFolderIsUnresolved(t *testing.T) {
	for _, name := range []string{"billing/src/main/resources/schema.graphqls", "xorders/src/main/resources/schema.graphqls"} {
		us := core.MergeFacts([]domain.UnitFact{
			graphqlProvider("acme/orders", "acme/orders", "src/main/resources/schema.graphqls"),
			graphqlClient(name),
		}, core.Classifier{})
		web := unitOf(us, "acme/web")
		if len(web.Calls) != 0 || len(web.UnresolvedUses) != 1 {
			t.Errorf("%s: Calls = %+v, UnresolvedUses = %+v", name, web.Calls, web.UnresolvedUses)
		}
	}
}

func TestAmbiguousRepositoryFolderMatchIsUnresolvedNotGuessed(t *testing.T) {
	us := core.MergeFacts([]domain.UnitFact{
		graphqlProvider("acme/orders", "acme/orders", "src/schema.graphqls"),
		graphqlProvider("acme/orders#b", "acme/orders", "orders/src/schema.graphqls"),
		graphqlClient("orders/src/schema.graphqls"),
	}, core.Classifier{})
	web := unitOf(us, "acme/web")
	if len(web.Calls) != 0 || len(web.UnresolvedUses) != 1 {
		t.Errorf("Calls = %+v, UnresolvedUses = %+v", web.Calls, web.UnresolvedUses)
	}
}

func TestGraphQLSchemaSuffixNeedsAPathBoundary(t *testing.T) {
	us := core.MergeFacts([]domain.UnitFact{
		graphqlProvider("acme/orders", "acme/orders", "api/myschema.graphqls"),
		graphqlClient("schema.graphqls"),
	}, core.Classifier{})
	web := unitOf(us, "acme/web")
	if len(web.Calls) != 0 || len(web.UnresolvedUses) != 1 {
		t.Errorf("Calls = %+v, UnresolvedUses = %+v", web.Calls, web.UnresolvedUses)
	}
}

func TestGraphQLSchemaUseWhoseOnlyMatchIsTheClientUnitItselfIsListedUnresolved(t *testing.T) {
	self := graphqlProvider("acme/web", "acme/web", "api/schema.graphqls")
	self.Uses = graphqlClient("api/schema.graphqls").Uses
	web := unitOf(core.MergeFacts([]domain.UnitFact{self}, core.Classifier{}), "acme/web")
	want := []core.UnresolvedUse{{Name: "api/schema.graphqls", Kind: core.GraphQLSchemaKind}}
	if len(web.Calls) != 0 || !reflect.DeepEqual(web.UnresolvedUses, want) {
		t.Errorf("Calls = %+v, UnresolvedUses = %+v, want the use listed", web.Calls, web.UnresolvedUses)
	}
}
