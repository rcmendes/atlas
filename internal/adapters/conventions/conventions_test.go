package conventions_test

import (
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/conventions"
	"github.com/rcmendes/atlas/internal/domain"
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
