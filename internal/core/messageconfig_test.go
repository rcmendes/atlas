package core_test

import (
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

// annotations flattens a Unit's Publishes / Consumes into "name direction provenance configuration" lines.
func annotations(u core.MapUnit) []string {
	var out []string
	for _, r := range u.PublishesConsumes {
		out = append(out, r.Name+" "+string(r.Direction)+" "+string(r.Provenance)+" "+string(r.Configuration))
	}
	return out
}

func linkAll(units []core.MapUnit, grants ...domain.TopicGrant) {
	core.LinkTopicGrants(units, grants)
	core.LinkMessageTypes(units)
}

func TestATopicFoundInSourceAndInTheACLIsConfirmedAndKeepsItsSourceEvidence(t *testing.T) {
	units := unitsOf(t,
		messaging("acme/a/orders", "orders", topicUse(domain.Publishes, "orders.raw")),
		messaging("acme/b/billing", "billing", topicUse(domain.Consumes, "orders.raw")))
	linkAll(units, grant("orders", "orders.raw", domain.Publishes, "acls/orders.yaml"))
	orders := byKey(units, "acme/a/orders")
	if got, want := annotations(orders), []string{"orders.raw publishes Extracted confirmed"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("orders = %q, want %q: one entry, Extracted from source, confirmed by the ACL", got, want)
	}
	if s := orders.PublishesConsumes[0].Source; s == nil || s.Extractor != "jvmmessaging" {
		t.Errorf("orders source = %+v, want the publish site, not the ACL file", s)
	}
}

func TestASourceTopicTheACLOmitsKeepsItsRelationshipAndIsFlaggedAsAMismatch(t *testing.T) {
	units := unitsOf(t,
		messaging("acme/a/orders", "orders", topicUse(domain.Publishes, "orders.raw"), topicUse(domain.Publishes, "orders.audit")),
		messaging("acme/b/billing", "billing", topicUse(domain.Consumes, "orders.raw"), topicUse(domain.Consumes, "orders.audit")))
	linkAll(units, grant("orders", "orders.raw", domain.Publishes, "acls/orders.yaml"))
	want := []string{"orders.audit publishes Extracted mismatch", "orders.raw publishes Extracted confirmed"}
	if got := annotations(byKey(units, "acme/a/orders")); !reflect.DeepEqual(got, want) {
		t.Errorf("orders = %q, want %q", got, want)
	}
	if got := annotations(byKey(units, "acme/b/billing")); !reflect.DeepEqual(got, []string{"orders.audit consumes Extracted ", "orders.raw consumes Extracted "}) {
		t.Errorf("billing = %q, want no annotation: no ACL names billing", got)
	}
}

func TestAnACLThatListsTheTopicInTheOtherDirectionIsAMismatch(t *testing.T) {
	units := unitsOf(t,
		messaging("acme/a/orders", "orders", topicUse(domain.Publishes, "orders.raw")),
		messaging("acme/b/billing", "billing", topicUse(domain.Consumes, "orders.raw")))
	linkAll(units, grant("orders", "orders.raw", domain.Consumes, "acls/orders.yaml"))
	got := annotations(byKey(units, "acme/a/orders"))
	if want := []string{"orders.raw consumes Inferred ", "orders.raw publishes Extracted mismatch"}; !reflect.DeepEqual(got, want) {
		t.Errorf("orders = %q, want %q", got, want)
	}
}

func TestATopicOnlyTheACLListsStaysInferredAndUnannotated(t *testing.T) {
	units := unitsOf(t,
		messaging("acme/a/orders", "orders"),
		messaging("acme/b/billing", "billing"))
	linkAll(units, grant("orders", "orders.raw", domain.Publishes, "acls/orders.yaml"))
	if got, want := annotations(byKey(units, "acme/a/orders")), []string{"orders.raw publishes Inferred "}; !reflect.DeepEqual(got, want) {
		t.Errorf("orders = %q, want %q", got, want)
	}
}

func TestATypedUseIsConfirmedByAnyOfItsTopicsInTheACLAndFlaggedWhenNoneIs(t *testing.T) {
	units := unitsOf(t,
		messaging("acme/a/orders", "orders", msg(domain.Publishes, "p.Placed", "orders-out", "orders-alt"), msg(domain.Publishes, "p.Audited", "audit-out"), msg(domain.Publishes, "p.Bare")),
		messaging("acme/b/billing", "billing", msg(domain.Consumes, "p.Placed"), msg(domain.Consumes, "p.Audited"), msg(domain.Consumes, "p.Bare")))
	linkAll(units, grant("orders", "orders-alt", domain.Publishes, "acls/orders.yaml"))
	got := annotations(byKey(units, "acme/a/orders"))
	want := []string{"orders-alt publishes Inferred ", "p.Audited publishes Extracted mismatch", "p.Bare publishes Extracted ", "p.Placed publishes Extracted confirmed"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("orders = %q, want %q (a use that names no Topic has nothing to compare)", got, want)
	}
}
