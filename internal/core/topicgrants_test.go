package core_test

import (
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

func service(key domain.UnitKey, name string) domain.UnitFact {
	repo, _, _ := cutLast(string(key))
	return domain.UnitFact{UnitKey: key, DisplayName: name, Kind: domain.Service, Provenance: domain.Extracted,
		Source: domain.Source{Repository: domain.RepositoryName(repo)}}
}

func cutLast(s string) (before, after string, ok bool) {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '/' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

func grant(unit, topic string, dir domain.Direction, file string) domain.TopicGrant {
	return domain.TopicGrant{Unit: unit, Topic: topic, Direction: dir,
		Source: domain.Source{Repository: "acme/deploy", SHA: "abc", Extractor: "conventions", Location: file}}
}

func unitsOf(t *testing.T, facts ...domain.UnitFact) []core.MapUnit {
	t.Helper()
	return core.MergeFacts(facts, core.Classifier{})
}

func byKey(units []core.MapUnit, key domain.UnitKey) core.MapUnit {
	for _, u := range units {
		if u.Key == key {
			return u
		}
	}
	return core.MapUnit{}
}

// The ACL files sit in a Repository that holds neither Unit; the placeholder name is matched to the Units here.
func TestGrantsFromAnotherRepositoryBecomeDirectedInferredRelationshipsJoinedOnTheTopic(t *testing.T) {
	units := unitsOf(t, service("acme/orders-repo/orders", "orders"), service("acme/payments-repo/payments", "payments"))
	core.LinkTopicGrants(units, []domain.TopicGrant{
		grant("orders", "orders.events", domain.Publishes, "acls/orders.yaml"),
		grant("payments", "orders.events", domain.Consumes, "acls/payments.yaml"),
	})
	src := domain.Source{Repository: "acme/deploy", SHA: "abc", Extractor: "conventions", Location: "acls/orders.yaml"}
	want := []core.TopicRelationship{{Name: "orders.events", Provenance: domain.Inferred, Direction: domain.Publishes, JoinKey: domain.JoinTopic, Source: &src}}
	if got := byKey(units, "acme/orders-repo/orders").PublishesConsumes; !reflect.DeepEqual(got, want) {
		t.Errorf("orders PublishesConsumes = %+v, want %+v", got, want)
	}
	got := byKey(units, "acme/payments-repo/payments").PublishesConsumes
	if len(got) != 1 || got[0].Direction != domain.Consumes || got[0].JoinKey != domain.JoinTopic || got[0].Provenance != domain.Inferred || got[0].Name != "orders.events" {
		t.Errorf("payments PublishesConsumes = %+v, want one Inferred consumes entry joined on the Topic", got)
	}
}

func TestGrantsAreMatchedByDisplayNameThenFolderAndAmbiguousNamesAreReported(t *testing.T) {
	units := unitsOf(t,
		service("acme/a/orders", "orders-service"), // matched by the folder of its key
		service("acme/b/billing", "billing"),
		service("acme/c/api", "api"), service("acme/d/api", "api"), // two Units both named api
	)
	unmatched, ambiguous := core.LinkTopicGrants(units, []domain.TopicGrant{
		grant("orders", "t.one", domain.Publishes, "acls/orders.yaml"),
		grant("billing", "t.two", domain.Consumes, "acls/billing.yaml"),
		grant("api", "t.three", domain.Publishes, "acls/api.yaml"),
		grant("ghost", "t.four", domain.Publishes, "acls/ghost.yaml"),
	})
	if len(byKey(units, "acme/a/orders").PublishesConsumes) != 1 || len(byKey(units, "acme/b/billing").PublishesConsumes) != 1 {
		t.Errorf("orders and billing should each hold one entry: %+v", units)
	}
	if len(byKey(units, "acme/c/api").PublishesConsumes) != 0 || len(byKey(units, "acme/d/api").PublishesConsumes) != 0 {
		t.Errorf("an ambiguous name must not guess a Unit: %+v", units)
	}
	if !reflect.DeepEqual(unmatched, []string{"ghost"}) || !reflect.DeepEqual(ambiguous, []string{"api"}) {
		t.Errorf("unmatched %v, ambiguous %v; want [ghost], [api]", unmatched, ambiguous)
	}
}

func TestDirectedEntryReplacesTheUndirectedDeploymentTopicOfTheSameNameOnly(t *testing.T) {
	src := domain.Source{Repository: "acme/orders-repo", Location: "deploy.yml"}
	f := service("acme/orders-repo/orders", "orders")
	f.Deployments = []domain.Deployment{{Tool: "kubernetes", Unit: "acme/orders-repo/orders", Topics: []string{"orders.events", "audit"}, Source: src}}
	units := unitsOf(t, f)
	core.LinkTopicGrants(units, []domain.TopicGrant{grant("orders", "orders.events", domain.Publishes, "acls/orders.yaml")})
	var got []string
	for _, r := range units[0].PublishesConsumes {
		got = append(got, r.Name+"/"+string(r.Direction))
	}
	if want := []string{"audit/", "orders.events/publishes"}; !reflect.DeepEqual(got, want) {
		t.Errorf("PublishesConsumes = %v, want %v", got, want)
	}
}

func TestGrantsLinkDeterministicallyWhateverTheirOrderAndRepeatsCollapse(t *testing.T) {
	grants := []domain.TopicGrant{
		grant("orders", "b.topic", domain.Publishes, "acls/orders.yaml"),
		grant("orders", "a.topic", domain.Consumes, "acls/orders.yaml"),
		grant("orders", "a.topic", domain.Publishes, "acls/orders.yaml"),
		grant("orders", "a.topic", domain.Publishes, "acls-copy/orders.yaml"), // same fact stated twice
	}
	link := func(gs []domain.TopicGrant) []core.TopicRelationship {
		units := unitsOf(t, service("acme/r/orders", "orders"))
		core.LinkTopicGrants(units, gs)
		return units[0].PublishesConsumes
	}
	first := link(grants)
	reversed := []domain.TopicGrant{grants[3], grants[2], grants[1], grants[0]}
	if second := link(reversed); !reflect.DeepEqual(first, second) {
		t.Fatalf("order of grants changed the result:\n%+v\n%+v", first, second)
	}
	var got []string
	for _, r := range first {
		got = append(got, r.Name+"/"+string(r.Direction))
	}
	if want := []string{"a.topic/consumes", "a.topic/publishes", "b.topic/publishes"}; !reflect.DeepEqual(got, want) {
		t.Errorf("entries %v, want %v", got, want)
	}
	if first[1].Source.Location != "acls-copy/orders.yaml" {
		t.Errorf("the first source by Repository and file wins: %s", first[1].Source.Location)
	}
}

// Fingerprints decide whether a Unit profile is stale, so linking updates them, and only for the Units it touches.
func TestLinkingGrantsUpdatesOnlyTheTouchedUnitsFingerprint(t *testing.T) {
	units := unitsOf(t, service("acme/r/orders", "orders"), service("acme/r/billing", "billing"))
	before := map[domain.UnitKey]string{}
	for _, u := range units {
		before[u.Key] = u.Fingerprint
	}
	core.LinkTopicGrants(units, []domain.TopicGrant{grant("orders", "t", domain.Publishes, "acls/orders.yaml")})
	if byKey(units, "acme/r/orders").Fingerprint == before["acme/r/orders"] {
		t.Error("orders fingerprint did not change")
	}
	if byKey(units, "acme/r/billing").Fingerprint != before["acme/r/billing"] {
		t.Error("billing fingerprint changed")
	}
	// the same Topic read instead of written is another fact
	other := unitsOf(t, service("acme/r/orders", "orders"))
	core.LinkTopicGrants(other, []domain.TopicGrant{grant("orders", "t", domain.Consumes, "acls/orders.yaml")})
	if other[0].Fingerprint == byKey(units, "acme/r/orders").Fingerprint {
		t.Error("direction is not part of the fingerprint")
	}
}

func library(key domain.UnitKey, name string) domain.UnitFact {
	f := service(key, name)
	f.Kind = domain.Library
	return f
}

// A Library does not deploy, so it never receives an ACL grant, even when its Display name is the placeholder text.
func TestGrantsLinkOnlyToServicesNotToALibraryWithTheSameDisplayName(t *testing.T) {
	units := unitsOf(t, library("acme/shared/orders-lib", "orders"), service("acme/a/orders-service", "orders-service"))
	unmatched, ambiguous := core.LinkTopicGrants(units, []domain.TopicGrant{
		grant("orders-service", "orders.events", domain.Publishes, "acls/orders-service.yaml"),
	})
	if got := byKey(units, "acme/shared/orders-lib").PublishesConsumes; len(got) != 0 {
		t.Errorf("the Library must not receive a grant: %+v", got)
	}
	if got := byKey(units, "acme/a/orders-service").PublishesConsumes; len(got) != 1 || got[0].Name != "orders.events" {
		t.Errorf("the Service should hold the grant: %+v", got)
	}
	if len(unmatched) != 0 || len(ambiguous) != 0 {
		t.Errorf("unmatched %v, ambiguous %v; want none", unmatched, ambiguous)
	}
}

// A Library whose Display name equals the Service's folder must neither win nor tie the match.
func TestAServiceAndALibrarySharingAPlaceholderNameLinkToTheServiceOnly(t *testing.T) {
	units := unitsOf(t, library("acme/shared/orders-lib", "orders"), service("acme/a/orders", "orders-service"))
	unmatched, ambiguous := core.LinkTopicGrants(units, []domain.TopicGrant{
		grant("orders", "orders.events", domain.Publishes, "acls/orders.yaml"),
	})
	if got := byKey(units, "acme/shared/orders-lib").PublishesConsumes; len(got) != 0 {
		t.Errorf("the Library must not win the match: %+v", got)
	}
	if got := byKey(units, "acme/a/orders").PublishesConsumes; len(got) != 1 {
		t.Errorf("the Service should hold the grant: %+v", got)
	}
	if len(unmatched) != 0 || len(ambiguous) != 0 {
		t.Errorf("unmatched %v, ambiguous %v; want none", unmatched, ambiguous)
	}
}

// Two Services still tie: the grant is refused, not guessed, and a same-named Library does not change that.
func TestTwoServicesWithTheSameNameStayAmbiguousEvenBesideALibrary(t *testing.T) {
	units := unitsOf(t, library("acme/shared/api-lib", "api"), service("acme/c/api", "api"), service("acme/d/api", "api"))
	_, ambiguous := core.LinkTopicGrants(units, []domain.TopicGrant{grant("api", "t", domain.Publishes, "acls/api.yaml")})
	if !reflect.DeepEqual(ambiguous, []string{"api"}) {
		t.Errorf("ambiguous = %v, want [api]", ambiguous)
	}
	for _, u := range units {
		if len(u.PublishesConsumes) != 0 {
			t.Errorf("no Unit may receive a tied grant: %+v", u)
		}
	}
}
