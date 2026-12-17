package conventions_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/conventions"
	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/testutil"
)

var rule, _ = domain.ConventionRuleOf("pin", "contract.pin.json", "provider", "tag", "asset")

var prior = []domain.UnitFact{{
	UnitKey: "acme/web", DisplayName: "web", Kind: domain.App, Provenance: domain.Extracted,
	Source: domain.Source{Repository: "acme/web"},
}}

func TestPinnedContractFileYieldsUsedInterfaceWithPin(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/web", Rev: "abc", Tree: map[string]string{
		"contract.pin.json": `{"provider":"acme/billing","tag":"billing-contract-v1.4.0","asset":"openapi.yaml"}`,
	}}
	got, err := conventions.Extractor{Rules: []domain.ConventionRule{rule}}.Extract(v, prior)
	if err != nil || len(got) != 1 || got[0].Provenance != domain.Extracted || len(got[0].Uses) != 1 {
		t.Fatal(got, err)
	}
	u := got[0].Uses[0]
	if u.Kind != domain.ContractUse || u.Provider != "acme/billing" || u.Pin != "billing-contract-v1.4.0" || u.Name != "openapi.yaml" ||
		u.Source.Location != "contract.pin.json" || u.Source.Extractor != "conventions" {
		t.Fatalf("%+v", u)
	}
}

func TestIncompleteOrUnmatchedFilesAreIgnored(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/web", Tree: map[string]string{
		"contract.pin.json": `{"provider":"acme/billing"}`,
		"other.json":        `{"provider":"acme/billing","tag":"v1","asset":"a"}`,
	}}
	if got, _ := (conventions.Extractor{Rules: []domain.ConventionRule{rule}}).Extract(v, prior); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestInvalidRulesAreRejected(t *testing.T) {
	for _, c := range [][5]string{{"", "f", "p", "t", "a"}, {"n", "[", "p", "t", "a"}, {"n", "f", "", "t", "a"}} {
		if _, err := domain.ConventionRuleOf(c[0], c[1], c[2], c[3], c[4]); err == nil {
			t.Fatal(c)
		}
	}
}

func TestNestedKeyPathResolvesInPinnedContractRule(t *testing.T) {
	nested, err := domain.ConventionRuleOf("pin", "contract.pin.json", "contract.provider", "contract.release.tag", "contract.asset")
	if err != nil {
		t.Fatal(err)
	}
	v := testutil.FileTree{Repo: "acme/web", Rev: "abc", Tree: map[string]string{
		"contract.pin.json": `{"contract":{"provider":"acme/billing","release":{"tag":"v1.4.0"},"asset":"openapi.yaml"}}`,
	}}
	got, err := conventions.Extractor{Rules: []domain.ConventionRule{nested}}.Extract(v, prior)
	if err != nil || len(got) != 1 || len(got[0].Uses) != 1 {
		t.Fatal(got, err)
	}
	if u := got[0].Uses[0]; u.Provider != "acme/billing" || u.Pin != "v1.4.0" || u.Name != "openapi.yaml" {
		t.Fatalf("%+v", u)
	}
}

func TestLiteralDottedTopLevelKeyStillWins(t *testing.T) {
	r, err := domain.ConventionRuleOf("pin", "contract.pin.json", "a.provider", "tag", "asset")
	if err != nil {
		t.Fatal(err)
	}
	v := testutil.FileTree{Repo: "acme/web", Tree: map[string]string{
		"contract.pin.json": `{"a.provider":"acme/billing","tag":"v1","asset":"x"}`,
	}}
	got, err := conventions.Extractor{Rules: []domain.ConventionRule{r}}.Extract(v, prior)
	if err != nil || len(got) != 1 || got[0].Uses[0].Provider != "acme/billing" {
		t.Fatal(got, err)
	}
}

func TestRuleWithUnknownKindStopsExtractionNamingTheRule(t *testing.T) {
	bad := domain.ConventionRule{Kind: "nope", Name: "mystery", File: "x.json"}
	_, err := conventions.Extractor{Rules: []domain.ConventionRule{bad}}.Extract(testutil.FileTree{Repo: "acme/web"}, prior)
	if err == nil || !strings.Contains(err.Error(), `"mystery"`) {
		t.Fatal(err)
	}
}

func TestRuleKindsAreValidatedAtConstruction(t *testing.T) {
	if _, err := domain.ConventionRuleOfKind("nope", "mystery", "f.json", "p", "t", "a"); err == nil || !strings.Contains(err.Error(), `"mystery"`) {
		t.Fatal(err)
	}
	r, err := domain.ConventionRuleOfKind("", "pin", "f.json", "p", "t", "a")
	if err != nil || r.Kind != domain.PinnedContractKind {
		t.Fatal(r, err)
	}
}

func TestPatternsEscapingTheRepositoryAreRejected(t *testing.T) {
	for _, p := range []string{"../f.json", "a/../../f.json", "/abs/f.json"} {
		if _, err := domain.ConventionRuleOf("pin", p, "p", "t", "a"); err == nil || !strings.Contains(err.Error(), p) {
			t.Fatal(p, err)
		}
	}
}

func TestTopicACLRuleCapturesTheUnitNameFromThePath(t *testing.T) {
	r, err := domain.TopicACLRuleOf("acls", "deploy/acls/*/{unit}.yaml", "reads", "writes")
	if err != nil || r.Kind != domain.TopicACLKind || r.Read != "reads" || r.Write != "writes" {
		t.Fatal(r, err)
	}
	match := r.UnitPathMatcher()
	for _, c := range []struct {
		file, unit string
		ok         bool
	}{
		{"deploy/acls/prod/orders.yaml", "orders", true},
		{"deploy/acls/prod/orders.yml", "", false},
		{"deploy/acls/orders.yaml", "", false},
		{"deploy/acls/prod/sub/orders.yaml", "", false},
		{"deploy/acls/prod/.yaml", "", false},
	} {
		if unit, ok := match(c.file); unit != c.unit || ok != c.ok {
			t.Errorf("match(%q) = %q, %v, want %q, %v", c.file, unit, ok, c.unit, c.ok)
		}
	}
}

func TestInvalidTopicACLRulesAreRejectedNamingThem(t *testing.T) {
	for _, c := range []struct{ name, file, read, write string }{
		{"", "a/{unit}.yaml", "r", "w"},
		{"acls", "a/orders.yaml", "r", "w"},
		{"acls", "a/{unit}/{unit}.yaml", "r", "w"},
		{"acls", "a/{unit}[.yaml", "r", "w"},
		{"acls", "../a/{unit}.yaml", "r", "w"},
		{"acls", "/a/{unit}.yaml", "r", "w"},
		{"acls", "a/{unit}.yaml", "", ""},
	} {
		if _, err := domain.TopicACLRuleOf(c.name, c.file, c.read, c.write); err == nil || (c.name != "" && !strings.Contains(err.Error(), `"acls"`)) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	if _, err := domain.TopicACLRuleOf("acls", "a/{unit}.yaml", "r", ""); err != nil {
		t.Errorf("a rule listing only reads is valid: %v", err)
	}
}

func mustACLRule(t *testing.T) domain.ConventionRule {
	t.Helper()
	r, err := domain.TopicACLRuleOf("acls", "acls/{unit}.yaml", "reads", "writes")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTopicACLFileYieldsOneGrantPerListedTopicWithItsDirection(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/deploy", Rev: "abc", Tree: map[string]string{
		"acls/orders.yaml":    "reads: [payments.events, inventory.updates]\nwrites: [orders.events]\n",
		"acls/payments.yaml":  "reads: [orders.events]\nwrites: [payments.events]\n",
		"acls/notes.txt":      "reads: [ignored]\n",
		"other/orders.yaml":   "reads: [ignored]\n",
		"acls/sub/extra.yaml": "reads: [ignored]\n",
	}}
	x := conventions.Extractor{Rules: []domain.ConventionRule{mustACLRule(t)}}
	got, err := x.ExtractGrants(v)
	if err != nil {
		t.Fatal(err)
	}
	src := func(f string) domain.Source {
		return domain.Source{Repository: "acme/deploy", SHA: "abc", Extractor: "conventions", Location: f}
	}
	want := []domain.TopicGrant{
		{Unit: "orders", Topic: "inventory.updates", Direction: domain.Consumes, Source: src("acls/orders.yaml")},
		{Unit: "orders", Topic: "orders.events", Direction: domain.Publishes, Source: src("acls/orders.yaml")},
		{Unit: "orders", Topic: "payments.events", Direction: domain.Consumes, Source: src("acls/orders.yaml")},
		{Unit: "payments", Topic: "orders.events", Direction: domain.Consumes, Source: src("acls/payments.yaml")},
		{Unit: "payments", Topic: "payments.events", Direction: domain.Publishes, Source: src("acls/payments.yaml")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractGrants = %+v, want %+v", got, want)
	}
}

func TestTopicACLRecordsOnlyTopicNamesNeverOtherKeysOrConnectionStrings(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/deploy", Rev: "abc", Tree: map[string]string{
		"acls/orders.yaml": "password: hunter2\nbootstrap: \"broker.internal:9092\"\n" +
			"reads: [\"kafka://svc:s3cret@broker:9092/payments\", 42, ok.topic]\nwrites: [orders.events]\n",
	}}
	got, err := conventions.Extractor{Rules: []domain.ConventionRule{mustACLRule(t)}}.ExtractGrants(v)
	var warns ports.Warnings
	if !errors.As(err, &warns) || len(warns) == 0 {
		t.Fatalf("want a skipped-entry warning, got %v", err)
	}
	for _, text := range []string{fmt.Sprintf("%+v", got), err.Error()} {
		for _, secret := range []string{"hunter2", "s3cret", "broker", "kafka://"} {
			if strings.Contains(text, secret) {
				t.Errorf("%q leaked into %s", secret, text)
			}
		}
	}
	var topics []string
	for _, g := range got {
		topics = append(topics, string(g.Direction)+" "+g.Topic)
	}
	if want := []string{"consumes ok.topic", "publishes orders.events"}; !reflect.DeepEqual(topics, want) {
		t.Fatalf("grants %v, want %v", topics, want)
	}
}

func TestTopicACLWarnsAboutAMalformedFileAndKeepsTheRest(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/deploy", Tree: map[string]string{
		"acls/bad.yaml":  "reads: [unclosed\n",
		"acls/good.yaml": "writes: [t.one]\n",
	}}
	got, err := conventions.Extractor{Rules: []domain.ConventionRule{mustACLRule(t)}}.ExtractGrants(v)
	var warns ports.Warnings
	if !errors.As(err, &warns) || len(warns) != 1 || !strings.Contains(warns[0], "acls/bad.yaml") || len(got) != 1 || got[0].Unit != "good" {
		t.Fatal(got, err)
	}
}

func TestTopicACLRuleYieldsNoFactsAndPinnedRulesYieldNoGrants(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/web", Rev: "abc", Tree: map[string]string{
		"acls/web.yaml":     "writes: [web.events]\n",
		"contract.pin.json": `{"provider":"acme/billing","tag":"v1","asset":"openapi.yaml"}`,
	}}
	x := conventions.Extractor{Rules: []domain.ConventionRule{mustACLRule(t), rule}}
	facts, err := x.Extract(v, prior)
	if err != nil || len(facts) != 1 || len(facts[0].Uses) != 1 {
		t.Fatal(facts, err)
	}
	grants, err := x.ExtractGrants(v)
	if err != nil || len(grants) != 1 || grants[0].Topic != "web.events" {
		t.Fatal(grants, err)
	}
}

const pluginPom = `<project>
  <build><plugins><plugin>
    <artifactId>acme-schema-plugin</artifactId>
    <configuration><schemaProvider>api/schema.graphqls</schemaProvider></configuration>
  </plugin></plugins></build>
</project>`

var pluginRule = mustPluginRule("schema-plugin", "pom.xml", "plugin/configuration/schemaProvider")

func mustPluginRule(name, file, element string) domain.ConventionRule {
	r, err := domain.GraphQLPluginRuleOf(name, file, element)
	if err != nil {
		panic(fmt.Sprintf("test setup: %v", err))
	}
	return r
}

func TestGraphQLPluginElementYieldsAGraphQLSchemaUse(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/web", Rev: "abc", Tree: map[string]string{"pom.xml": pluginPom}}
	got, err := conventions.Extractor{Rules: []domain.ConventionRule{pluginRule}}.Extract(v, prior)
	if err != nil || len(got) != 1 || len(got[0].Uses) != 1 {
		t.Fatal(got, err)
	}
	u := got[0].Uses[0]
	if u.Kind != domain.GraphQLSchemaUse || u.Name != "api/schema.graphqls" || u.Source.Location != "pom.xml" || u.Source.Extractor != "conventions" {
		t.Fatalf("%+v", u)
	}
}

func pluginClientFacts(t *testing.T, provider ...domain.UnitFact) core.MapUnit {
	t.Helper()
	v := testutil.FileTree{Repo: "acme/web", Rev: "abc", Tree: map[string]string{"pom.xml": pluginPom}}
	uses, err := conventions.Extractor{Rules: []domain.ConventionRule{pluginRule}}.Extract(v, prior)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range core.MergeFacts(append(append(provider, prior...), uses...), core.Classifier{}) {
		if u.Key == "acme/web" {
			return u
		}
	}
	t.Fatal("acme/web is not in the Map")
	return core.MapUnit{}
}

func TestGraphQLPluginProviderInTheWorkspaceBecomesACallToItsInterface(t *testing.T) {
	src := domain.Source{Repository: "acme/orders", Extractor: "graphql", Location: "api/schema.graphqls"}
	orders := domain.UnitFact{UnitKey: "acme/orders", DisplayName: "orders", Kind: domain.Service, Provenance: domain.Extracted, Source: src,
		Provides: []domain.Interface{{Kind: domain.GraphQL, Name: "api/schema.graphqls", Provenance: domain.Extracted, Source: src}}}
	web := pluginClientFacts(t, orders)
	want := []core.Call{{To: "acme/orders", Via: "api/schema.graphqls", Provenance: domain.Extracted, Interface: "api/schema.graphqls"}}
	if !reflect.DeepEqual(web.Calls, want) || len(web.UnresolvedUses) != 0 {
		t.Fatalf("Calls = %+v, UnresolvedUses = %+v, want Calls %+v and none unresolved", web.Calls, web.UnresolvedUses, want)
	}
}

func TestGraphQLPluginProviderOutsideTheWorkspaceIsAnUnresolvedUse(t *testing.T) {
	web := pluginClientFacts(t)
	want := []core.UnresolvedUse{{Name: "api/schema.graphqls", Kind: core.GraphQLSchemaKind}}
	if len(web.Calls) != 0 || !reflect.DeepEqual(web.UnresolvedUses, want) {
		t.Fatalf("Calls = %+v, UnresolvedUses = %+v, want no Calls and %+v", web.Calls, web.UnresolvedUses, want)
	}
}

func TestGraphQLPluginRuleNeverRecordsAnEndpointOrReadsOtherElements(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/web", Tree: map[string]string{"pom.xml": `<project><plugin><configuration>
		<schemaProvider>https://user:secret@graph.example.test/graphql</schemaProvider>
		<token>t0ken</token></configuration></plugin></project>`}}
	got, err := conventions.Extractor{Rules: []domain.ConventionRule{pluginRule}}.Extract(v, prior)
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

func TestGraphQLPluginRulesEscapingTheRepositoryAreRejected(t *testing.T) {
	for _, c := range [][2]string{{"../pom.xml", "plugin/provider"}, {"/abs/pom.xml", "plugin/provider"}, {"pom.xml", "../plugin/provider"}, {"pom.xml", "/plugin/provider"}} {
		_, err := domain.GraphQLPluginRuleOf("schema-plugin", c[0], c[1])
		if err == nil || !strings.Contains(err.Error(), `"schema-plugin"`) || !strings.Contains(err.Error(), "escapes the Repository") {
			t.Fatal(c, err)
		}
	}
	if _, err := domain.GraphQLPluginRuleOf("schema-plugin", "pom.xml", ""); err == nil {
		t.Fatal("empty element path accepted")
	}
}

func pluginUsesOf(t *testing.T, rule domain.ConventionRule, tree map[string]string) []domain.UnitFact {
	t.Helper()
	got, err := conventions.Extractor{Rules: []domain.ConventionRule{rule}}.Extract(testutil.FileTree{Repo: "acme/web", Rev: "abc", Tree: tree}, prior)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestGraphQLPluginValueStartingWithAPlaceholderKeepsTheRestOfThePath(t *testing.T) {
	got := pluginUsesOf(t, pluginRule, map[string]string{"pom.xml": `<project><plugin><configuration>
		<schemaProvider>${project.basedir}/src/main/resources/schema.graphqls</schemaProvider></configuration></plugin></project>`})
	if len(got) != 1 || len(got[0].Uses) != 1 || got[0].Uses[0].Kind != domain.GraphQLSchemaUse || got[0].Uses[0].Name != "src/main/resources/schema.graphqls" {
		t.Fatalf("got %+v, want one GraphQL schema use named without the placeholder", got)
	}
}

func TestGraphQLPluginValueThatIsOnlyAPlaceholderIsListedNotDropped(t *testing.T) {
	got := pluginUsesOf(t, pluginRule, map[string]string{"pom.xml": `<project><plugin><configuration>
		<schemaProvider>${schema.path}</schemaProvider></configuration></plugin></project>`})
	if len(got) != 1 || len(got[0].Uses) != 1 || got[0].Uses[0].Name != "${schema.path}" {
		t.Fatalf("got %+v, want the unresolved placeholder kept as the use name", got)
	}
}

func TestGraphQLPluginElementUnderADifferentParentDoesNotMatch(t *testing.T) {
	got := pluginUsesOf(t, pluginRule, map[string]string{"pom.xml": `<project><plugin><other>
		<schemaProvider>api/schema.graphqls</schemaProvider></other></plugin></project>`})
	if len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestGraphQLPluginFileNotMatchingTheGlobIsIgnored(t *testing.T) {
	got := pluginUsesOf(t, pluginRule, map[string]string{"other.xml": pluginPom, "sub/other.xml": pluginPom})
	if len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}
