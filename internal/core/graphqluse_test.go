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
