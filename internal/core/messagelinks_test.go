package core_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

func jvmSource(file string) domain.Source {
	return domain.Source{Repository: "acme/x", SHA: "abc", Extractor: "jvmmessaging", Location: file, Line: 7}
}

// messaging is a Service unit with the uses the JVM messaging Extractor found in it.
func messaging(key domain.UnitKey, name string, uses ...domain.InterfaceUse) domain.UnitFact {
	f := service(key, name)
	f.Uses = uses
	return f
}

func msg(dir domain.Direction, typ string, topics ...string) domain.InterfaceUse {
	return domain.InterfaceUse{Kind: domain.MessageUse, Name: typ, Direction: dir, Topics: topics, Source: jvmSource(string(dir) + ".java")}
}

func topicUse(dir domain.Direction, topic string) domain.InterfaceUse {
	return domain.InterfaceUse{Kind: domain.TopicUse, Name: topic, Direction: dir, Source: jvmSource(string(dir) + "-topic.java")}
}

// relations flattens a Unit's Publishes / Consumes into "name direction joinKey" lines.
func relations(u core.MapUnit) []string {
	var out []string
	for _, r := range u.PublishesConsumes {
		out = append(out, fmt.Sprintf("%s %s %s", r.Name, r.Direction, r.JoinKey))
	}
	return out
}

func TestUnitsJoinOnAMessageTypeBothSidesNameEvenWhenTheirTopicsDiffer(t *testing.T) {
	units := unitsOf(t,
		messaging("acme/orders-repo/orders", "orders", msg(domain.Publishes, "p.OrderPlaced", "orders-out")),
		messaging("acme/billing-repo/billing", "billing", msg(domain.Consumes, "p.OrderPlaced", "billing-in")))
	core.LinkMessageTypes(units)
	if got, want := relations(byKey(units, "acme/orders-repo/orders")), []string{"p.OrderPlaced publishes message-type"}; !reflect.DeepEqual(got, want) {
		t.Errorf("orders = %q, want %q", got, want)
	}
	if got, want := relations(byKey(units, "acme/billing-repo/billing")), []string{"p.OrderPlaced consumes message-type"}; !reflect.DeepEqual(got, want) {
		t.Errorf("billing = %q, want %q (a Message type joins whatever Topic each side names)", got, want)
	}
	if r := byKey(units, "acme/orders-repo/orders").PublishesConsumes[0]; r.Provenance != domain.Extracted || r.Source == nil || r.Source.Location != "publishes.java" {
		t.Errorf("orders relationship = %+v, want Extracted with the publish site as Source", r)
	}
}

func TestAMessageTypeOnlyOneSideNamesIsNoRelationship(t *testing.T) {
	units := unitsOf(t,
		messaging("acme/a/orders", "orders", msg(domain.Publishes, "p.Lonely")),
		messaging("acme/b/billing", "billing", msg(domain.Consumes, "p.Other")),
		messaging("acme/c/self", "self", msg(domain.Publishes, "p.Mine"), msg(domain.Consumes, "p.Mine")))
	core.LinkMessageTypes(units)
	for _, u := range units {
		if len(u.PublishesConsumes) != 0 {
			t.Errorf("%s = %q, want no relationship: no other Unit is on the other side of the Message type", u.Key, relations(u))
		}
	}
}

func TestUntypedMessagesFallBackToTheTopicOnBothSides(t *testing.T) {
	units := unitsOf(t,
		messaging("acme/a/orders", "orders", topicUse(domain.Publishes, "orders.raw"), topicUse(domain.Publishes, "nobody.reads")),
		messaging("acme/b/billing", "billing", topicUse(domain.Consumes, "orders.raw")))
	core.LinkMessageTypes(units)
	if got, want := relations(byKey(units, "acme/a/orders")), []string{"orders.raw publishes topic"}; !reflect.DeepEqual(got, want) {
		t.Errorf("orders = %q, want %q", got, want)
	}
	if got, want := relations(byKey(units, "acme/b/billing")), []string{"orders.raw consumes topic"}; !reflect.DeepEqual(got, want) {
		t.Errorf("billing = %q, want %q", got, want)
	}
}

func TestATypedUseWhoseTypeIsNotSharedStillJoinsOnItsTopic(t *testing.T) {
	units := unitsOf(t,
		messaging("acme/a/orders", "orders", msg(domain.Publishes, "p.A", "shared")),
		messaging("acme/b/billing", "billing", msg(domain.Consumes, "p.B", "shared")))
	core.LinkMessageTypes(units)
	if got, want := relations(byKey(units, "acme/a/orders")), []string{"shared publishes topic"}; !reflect.DeepEqual(got, want) {
		t.Errorf("orders = %q, want %q", got, want)
	}
	if got, want := relations(byKey(units, "acme/b/billing")), []string{"shared consumes topic"}; !reflect.DeepEqual(got, want) {
		t.Errorf("billing = %q, want %q", got, want)
	}
}

func TestAJoinedMessageTypeAddsNoTopicEntryForTheSameUse(t *testing.T) {
	units := unitsOf(t,
		messaging("acme/a/orders", "orders", msg(domain.Publishes, "p.A", "shared")),
		messaging("acme/b/billing", "billing", msg(domain.Consumes, "p.A", "shared")))
	core.LinkMessageTypes(units)
	if got, want := relations(byKey(units, "acme/a/orders")), []string{"p.A publishes message-type"}; !reflect.DeepEqual(got, want) {
		t.Errorf("orders = %q, want only the Message type join", got)
	}
}

func TestATopicFromAnACLFileJoinsWithASourceTopicAndKeepsOneEntry(t *testing.T) {
	units := unitsOf(t,
		messaging("acme/a/orders", "orders", topicUse(domain.Publishes, "orders.raw")),
		messaging("acme/b/billing", "billing"))
	core.LinkTopicGrants(units, []domain.TopicGrant{grant("billing", "orders.raw", domain.Consumes, "acls/billing.yaml")})
	core.LinkMessageTypes(units)
	if got, want := relations(byKey(units, "acme/a/orders")), []string{"orders.raw publishes topic"}; !reflect.DeepEqual(got, want) {
		t.Errorf("orders = %q, want %q: the ACL consumer is the other side of the source publisher", got, want)
	}
	if got, want := relations(byKey(units, "acme/b/billing")), []string{"orders.raw consumes topic"}; !reflect.DeepEqual(got, want) {
		t.Errorf("billing = %q, want the one ACL entry", got)
	}
}

func TestJoiningMessageTypesChangesTheFingerprintAndTheMergeKeepsThePublishedTypeApart(t *testing.T) {
	facts := []domain.UnitFact{
		messaging("acme/a/orders", "orders", msg(domain.Publishes, "p.A", "t")),
		messaging("acme/b/billing", "billing", msg(domain.Consumes, "p.A", "t"))}
	units := core.MergeFacts(facts, core.Classifier{})
	before := byKey(units, "acme/a/orders").Fingerprint
	core.LinkMessageTypes(units)
	if after := byKey(units, "acme/a/orders").Fingerprint; after == before {
		t.Error("a new Publishes relationship left the fingerprint unchanged, so the Unit profile would not go stale")
	}
	pub := byKey(units, "acme/a/orders").UsedInterfaces
	if len(pub) != 1 || pub[0].Kind != domain.Message || pub[0].Direction != domain.Publishes || pub[0].Name != "p.A" {
		t.Errorf("orders UsedInterfaces = %+v, want p.A as a published Message type", pub)
	}
	con := byKey(units, "acme/b/billing").UsedInterfaces
	if len(con) != 1 || con[0].Direction != "" {
		t.Errorf("billing UsedInterfaces = %+v, want p.A with no Direction (a consumed Message type, as before)", con)
	}
}

func TestAnUnresolvedPublishedPayloadIsAnUnresolvedUse(t *testing.T) {
	u := unitsOf(t, messaging("acme/a/orders", "orders",
		domain.InterfaceUse{Kind: domain.UnresolvedPayloadUse, Name: "Mystery", Direction: domain.Publishes, Source: jvmSource("P.java")}))[0]
	if !reflect.DeepEqual(u.UnresolvedUses, []core.UnresolvedUse{{Name: "Mystery", Kind: "message-type"}}) {
		t.Errorf("UnresolvedUses = %+v, want the payload as an Unresolved use", u.UnresolvedUses)
	}
}

func TestADirectedEntryReplacesTheUndirectedDeploymentEntryOfTheSameTopic(t *testing.T) {
	orders := messaging("acme/a/orders", "orders", topicUse(domain.Publishes, "orders.raw"))
	orders.Deployments = []domain.Deployment{{Tool: "Docker Compose", Unit: "acme/a/orders", Topics: []string{"orders.raw", "audit.log"}, Source: jvmSource("compose.yaml")}}
	units := unitsOf(t, orders, messaging("acme/b/billing", "billing", topicUse(domain.Consumes, "orders.raw")))
	if got, want := relations(byKey(units, "acme/a/orders")), []string{"audit.log  ", "orders.raw  "}; !reflect.DeepEqual(got, want) {
		t.Fatalf("before linking, orders = %q, want the two undirected deployment entries %q", got, want)
	}
	core.LinkMessageTypes(units)
	if got, want := relations(byKey(units, "acme/a/orders")), []string{"audit.log  ", "orders.raw publishes topic"}; !reflect.DeepEqual(got, want) {
		t.Errorf("orders = %q, want %q: the directed entry replaces the undirected one of the same Topic and leaves other Topics alone", got, want)
	}
}
