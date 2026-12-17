package graphql_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/graphql"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/testutil"
)

var prior = []domain.UnitFact{{
	UnitKey: "acme/orders", DisplayName: "orders", Kind: domain.Service, Provenance: domain.Extracted,
	Source:     domain.Source{Repository: "acme/orders"},
	Components: []domain.Component{{Key: "acme/orders#api", Path: "api"}},
}}

const schema = `# the root
"""Block description with type Query { fake: Int }"""
type Query {
  "one order"
  order(id: ID!, opts: [String!] = ["a", "b"]): Order @deprecated(reason: "x { y }")
  orders: [Order!]!
}

type Mutation {
  createOrder(input: NewOrder!): Order
}

type Subscription { orderPlaced: Order }

type Order { id: ID! secret: String }

extend type Query {
  # comment
  me: User
}
`

func TestRootFieldsBecomeEntryPointsUnderGraphQLInterface(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/orders", Rev: "abc", Tree: map[string]string{"api/schema.graphql": schema}}
	got, err := graphql.Extractor{}.Extract(v, prior)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	in := got[0].Provides
	if len(in) != 1 || in[0].Kind != domain.GraphQL || in[0].Name != "api/schema.graphql" {
		t.Fatalf("%+v", in)
	}
	type row struct {
		name string
		line int
	}
	var rows []row
	for _, e := range got[0].EntryPoints {
		if e.Kind != domain.OperationEntry || e.Component != "acme/orders#api" || e.Source.Location != "api/schema.graphql" ||
			e.Interface == nil || *e.Interface != (domain.InterfaceRef{Kind: domain.GraphQL, Name: "api/schema.graphql"}) {
			t.Fatalf("%+v", e)
		}
		rows = append(rows, row{e.Name, e.Source.Line})
	}
	want := []row{{"Query.order", 5}, {"Query.orders", 6}, {"Mutation.createOrder", 10}, {"Subscription.orderPlaced", 13}, {"Query.me", 19}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("%v", rows)
	}
}

func TestSchemaWithNoRootFieldsDefinesNoInterface(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/orders", Tree: map[string]string{
		"a.graphql": "type Order { id: ID! }\ntype Query\n",
		"b.gql":     "# only a comment\n",
	}}
	got, err := graphql.Extractor{}.Extract(v, prior)
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

func TestMalformedSchemaIsSkippedWithAWarningNamingIt(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/orders", Tree: map[string]string{
		"bad.graphql": "type Query { a: Int ",
		"ok.graphql":  "type Query { a: Int }",
	}}
	got, err := graphql.Extractor{}.Extract(v, prior)
	var w ports.Warnings
	if !errors.As(err, &w) || len(w) != 1 || !strings.Contains(w[0], "bad.graphql") {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0].EntryPoints) != 1 {
		t.Fatalf("scan should go on: %+v", got)
	}
}

func TestContractListedUnderUsesIsNotProvided(t *testing.T) {
	p := append([]domain.UnitFact{}, prior...)
	p = append(p, domain.UnitFact{UnitKey: "acme/orders", Provenance: domain.Descriptor,
		Uses: []domain.InterfaceUse{{Kind: domain.ContractUse, Name: "api/schema.graphql"}}})
	v := testutil.FileTree{Repo: "acme/orders", Tree: map[string]string{"api/schema.graphql": schema, "api/other.graphql": "type Query { a: Int }"}}
	got, err := graphql.Extractor{}.Extract(v, p)
	if err != nil || len(got) != 1 || got[0].Provides[0].Name != "api/other.graphql" {
		t.Fatal(got, err)
	}
}

var clientPrior = []domain.UnitFact{{
	UnitKey: "acme/web", Path: "web", DisplayName: "web", Kind: domain.Service, Provenance: domain.Extracted,
	Source: domain.Source{Repository: "acme/web"},
}, {
	UnitKey: "acme/web#client", Path: "web/client", DisplayName: "client", Kind: domain.Library, Provenance: domain.Extracted,
	Source: domain.Source{Repository: "acme/web"},
}}

const codegenPom = `<project>
  <build><plugins><plugin>
    <groupId>io.github.kobylynskyi</groupId>
    <artifactId>graphql-codegen-maven-plugin</artifactId>
    <configuration>
      <graphqlSchemaPaths>
        <path>${project.basedir}/../../orders/src/main/resources/schema.graphqls</path>
        <path>https://user:s3cret@api.example.com/graphql</path>
      </graphqlSchemaPaths>
      <apiKey>topsecret</apiKey>
    </configuration>
  </plugin></plugins></build>
</project>`

func usesOf(t *testing.T, tree map[string]string) []domain.UnitFact {
	t.Helper()
	v := testutil.FileTree{Repo: "acme/web", Rev: "abc", Tree: tree}
	got, err := graphql.Extractor{}.Extract(v, clientPrior)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestCodegenPomNamesSchemaAsAUseOfTheModulesUnit(t *testing.T) {
	got := usesOf(t, map[string]string{"web/client/pom.xml": codegenPom})
	if len(got) != 1 || got[0].UnitKey != "acme/web#client" {
		t.Fatalf("want one fact for the Unit whose module holds the pom, got %+v", got)
	}
	want := []domain.InterfaceUse{{Kind: domain.GraphQLSchemaUse, Name: "orders/src/main/resources/schema.graphqls",
		Source: domain.Source{Repository: "acme/web", SHA: "abc", Extractor: "graphql", Location: "web/client/pom.xml"}}}
	if !reflect.DeepEqual(got[0].Uses, want) {
		t.Errorf("Uses = %+v, want %+v (an endpoint URL and other config values must not be recorded)", got[0].Uses, want)
	}
}

func TestCodegenYamlSchemaEntriesAreUsesAndEndpointsAreDropped(t *testing.T) {
	got := usesOf(t, map[string]string{"web/codegen.yml": "schema:\n  - ../orders/schema.graphqls\n  - https://token@gw.example.com/graphql:\n      headers:\n        Authorization: Bearer abc\ngenerates:\n  out.ts: {}\n"})
	if len(got) != 1 || got[0].UnitKey != "acme/web" {
		t.Fatalf("%+v", got)
	}
	if len(got[0].Uses) != 1 || got[0].Uses[0].Kind != domain.GraphQLSchemaUse || got[0].Uses[0].Name != "orders/schema.graphqls" {
		t.Errorf("Uses = %+v, want only orders/schema.graphqls", got[0].Uses)
	}
	scalar := usesOf(t, map[string]string{"web/codegen.yaml": "schema: ./schema.graphqls\n"})
	if len(scalar) != 1 || len(scalar[0].Uses) != 1 || scalar[0].Uses[0].Name != "schema.graphqls" {
		t.Errorf("scalar schema: %+v", scalar)
	}
}

func TestCodegenConfigsNamingNoSchemaOrNoUnitYieldNothing(t *testing.T) {
	got := usesOf(t, map[string]string{
		"web/pom.xml":       "<project><artifactId>x</artifactId></project>",
		"web/codegen.yml":   "generates: {}\n",
		"other/codegen.yml": "schema: a.graphqls\n",
	})
	if len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

// unreadable is a view whose Read fails for the named file, as a file removed or unreadable mid-scan does.
type unreadable struct {
	testutil.FileTree
	file string
}

func (u unreadable) Read(p string) ([]byte, bool) {
	if p == u.file {
		return nil, false
	}
	return u.FileTree.Read(p)
}

func TestUnreadableCodegenConfigIsAWarningNamingIt(t *testing.T) {
	v := unreadable{FileTree: testutil.FileTree{Repo: "acme/web", Rev: "abc", Tree: map[string]string{"web/codegen.yml": "schema: a.graphqls\n"}}, file: "web/codegen.yml"}
	got, err := graphql.Extractor{}.Extract(v, clientPrior)
	var w ports.Warnings
	if !errors.As(err, &w) || len(w) != 1 || !strings.Contains(w[0], "web/codegen.yml: codegen config not read") {
		t.Fatalf("want a codegen config not read warning naming the file, got %v", err)
	}
	if len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestPlaceholderIsStrippedFromAPomSchemaPath(t *testing.T) {
	pom := "<project><graphqlSchemaPaths><path>${project.basedir}/src/main/resources/schema.graphqls</path></graphqlSchemaPaths></project>"
	got := usesOf(t, map[string]string{"web/pom.xml": pom})
	if len(got) != 1 || len(got[0].Uses) != 1 || got[0].Uses[0].Name != "src/main/resources/schema.graphqls" {
		t.Errorf("got %+v, want the name without the placeholder", got)
	}
}

func TestPomSchemaPathThatIsOnlyAPlaceholderIsListedNotDropped(t *testing.T) {
	pom := "<project><graphqlSchemaPaths><path>${schema.path}</path></graphqlSchemaPaths></project>"
	got := usesOf(t, map[string]string{"web/pom.xml": pom})
	if len(got) != 1 || len(got[0].Uses) != 1 || got[0].Uses[0].Name != "${schema.path}" {
		t.Errorf("got %+v, want the unresolved placeholder kept as the use name", got)
	}
}

func TestPomUnderSrcOrTargetIsNotACodegenConfig(t *testing.T) {
	for _, p := range []string{"web/src/test/resources/pom.xml", "web/target/pom.xml", "web/target/classes/x/pom.xml"} {
		if got := usesOf(t, map[string]string{p: codegenPom}); len(got) != 0 {
			t.Errorf("%s: got %+v, want nothing", p, got)
		}
	}
	if got := usesOf(t, map[string]string{"web/srcs/pom.xml": codegenPom}); len(got) != 1 {
		t.Errorf("web/srcs/pom.xml: got %+v, want the use kept", got)
	}
}
