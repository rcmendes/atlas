package core_test

import (
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

func area(repo domain.RepositoryName, name string) domain.ProductArea {
	return domain.ProductArea{Name: name, Source: domain.Source{Repository: repo, SHA: "hubsha", Extractor: "product-areas", Location: "docs/product/areas/" + name}}
}

func extractedUnit(key domain.UnitKey, path, name string, components ...domain.Component) domain.UnitFact {
	return domain.UnitFact{UnitKey: key, Path: path, DisplayName: name, Kind: domain.Service, Provenance: domain.Extracted,
		Source: domain.Source{Repository: "acme/api", SHA: "codesha", Extractor: "cargo"}, Components: components}
}

func component(unit domain.UnitKey, path, name string) domain.Component {
	return domain.Component{Key: domain.ComponentKey(string(unit) + "/" + path), Path: path, DisplayName: name, Provenance: domain.Extracted,
		Source: domain.Source{Repository: "acme/api", SHA: "codesha", Extractor: "cargo"}}
}

func TestInferDomainFactsMatchesComponentAndWholeUnitTokens(t *testing.T) {
	api := extractedUnit("acme/api", "", "api",
		component("acme/api", "crates/scheduling", "scheduling"),
		component("acme/api", "crates/portal", "portal-api"),
		component("acme/api", "crates/audit", "audit"),
	)
	financial := extractedUnit("acme/financial", "", "financial-api")
	areas := []domain.ProductArea{
		area("acme/hub", "discovery-portal"),
		area("acme/hub", "financial"),
		area("acme/hub", "scheduling"),
	}
	got := core.InferDomainFacts([]domain.UnitFact{api, financial}, areas)
	if len(got) != 3 {
		t.Fatalf("%+v", got)
	}
	byDomain := map[string]domain.UnitFact{}
	for _, f := range got {
		name := ""
		if len(f.Domains) > 0 {
			name = f.Domains[0]
		}
		if len(f.Components) > 0 {
			name = f.Components[0].Domains[0]
		}
		byDomain[name] = f
		if f.Provenance != domain.Inferred {
			t.Errorf("provenance: %+v", f)
		}
	}
	portal, ok := byDomain["discovery-portal"]
	if !ok {
		t.Fatalf("missing discovery-portal fact: %+v", got)
	}
	scheduling, ok := byDomain["scheduling"]
	if !ok {
		t.Fatalf("missing scheduling fact: %+v", got)
	}
	unitFinancial, ok := byDomain["financial"]
	if !ok {
		t.Fatalf("missing financial fact: %+v", got)
	}
	if len(portal.Components) != 1 || portal.Components[0].Key != "acme/api/crates/portal" ||
		portal.Components[0].Provenance != domain.Inferred || portal.Components[0].Source != area("acme/hub", "discovery-portal").Source {
		t.Fatalf("%+v", portal)
	}
	if len(scheduling.Components) != 1 || scheduling.Components[0].Key != "acme/api/crates/scheduling" {
		t.Fatalf("%+v", scheduling)
	}
	if len(unitFinancial.Domains) != 1 || unitFinancial.Domains[0] != "financial" || len(unitFinancial.Components) != 0 {
		t.Fatalf("%+v", unitFinancial)
	}
	for _, f := range got {
		if len(f.Components) > 0 && f.Components[0].Key == "acme/api/crates/audit" {
			t.Fatalf("audit must not be assigned: %+v", f)
		}
	}
}

func TestInferDomainFactsUsesTheRootRepositoryNameForWholeUnits(t *testing.T) {
	u := extractedUnit("acme/scheduling", "", "api")
	u.Source.Repository = "acme/scheduling"
	got := core.InferDomainFacts([]domain.UnitFact{u}, []domain.ProductArea{area("acme/hub", "scheduling")})
	if len(got) != 1 || len(got[0].Domains) != 1 || got[0].Domains[0] != "scheduling" {
		t.Fatalf("%+v", got)
	}
}

func TestInferDomainFactsYieldsNothingWithoutAreasOrMatches(t *testing.T) {
	u := extractedUnit("acme/api", "", "api", component("acme/api", "crates/audit", "audit"))
	if got := core.InferDomainFacts([]domain.UnitFact{u}, nil); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	if got := core.InferDomainFacts([]domain.UnitFact{u}, []domain.ProductArea{area("acme/hub", "scheduling")}); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestInferDomainFactsDoesNotOverrideStatedDomains(t *testing.T) {
	areas := []domain.ProductArea{area("acme/hub", "scheduling")}
	extracted := extractedUnit("acme/api", "", "api",
		component("acme/api", "crates/scheduling", "scheduling"),
		component("acme/api", "crates/calendar", "calendar"),
	)
	stated := domain.UnitFact{UnitKey: "acme/api", Provenance: domain.Descriptor, Source: domain.Source{Repository: "acme/api", Extractor: "descriptor"}, Components: []domain.Component{
		{Key: "acme/api/crates/scheduling", Path: "crates/scheduling", Domains: []string{"Timetabling"}, Provenance: domain.Descriptor},
	}}
	got := core.InferDomainFacts([]domain.UnitFact{extracted, stated}, areas)
	if len(got) != 0 {
		t.Fatalf("a Descriptor-stated Component Domain must suppress inference at that Component: %+v", got)
	}

	unitWithDomain := extractedUnit("acme/scheduling", "", "scheduling-api")
	unitWithDomain.Domains = []string{"Agenda"}
	if got := core.InferDomainFacts([]domain.UnitFact{unitWithDomain}, areas); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestInferDomainFactsIgnoresRemovedUnitsAndComponents(t *testing.T) {
	areas := []domain.ProductArea{area("acme/hub", "scheduling")}
	extracted := extractedUnit("acme/api", "", "api", component("acme/api", "crates/scheduling", "scheduling"))
	removeComponent := domain.UnitFact{UnitKey: "acme/api", Provenance: domain.Descriptor, Source: domain.Source{Repository: "acme/api", Extractor: "descriptor"}, Components: []domain.Component{
		{Key: "acme/api/crates/scheduling", Path: "crates/scheduling", Removed: true, Provenance: domain.Descriptor},
	}}
	if got := core.InferDomainFacts([]domain.UnitFact{extracted, removeComponent}, areas); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	removedUnit := extractedUnit("acme/scheduling", "", "scheduling-api")
	removeUnit := domain.UnitFact{UnitKey: "acme/scheduling", Provenance: domain.Descriptor, Removed: true, Source: domain.Source{Repository: "acme/scheduling", Extractor: "descriptor"}}
	if got := core.InferDomainFacts([]domain.UnitFact{removedUnit, removeUnit}, areas); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestInferDomainFactsDeduplicatesAreasDeterministically(t *testing.T) {
	u := extractedUnit("acme/scheduling", "", "scheduling-api")
	a := area("z/hub", "scheduling")
	b := area("a/hub", "scheduling")
	got := core.InferDomainFacts([]domain.UnitFact{u}, []domain.ProductArea{a, b})
	if len(got) != 1 || got[0].Source.Repository != "a/hub" || len(got[0].Domains) != 1 {
		t.Fatalf("%+v", got)
	}
}
