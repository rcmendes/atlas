package jvmmessaging_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/jvmmessaging"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// publisherType is an invented publisher type name: the Extractor knows no publisher type but the ones its settings name.
const publisherType = "Outbox"

func publishingExtractor(p cannedParser) jvmmessaging.Extractor {
	e := jvmmessaging.Extractor{NewParser: func() jvmmessaging.Parser { return p }}
	return e.WithSettings(ports.Settings{"publisherTypes": []any{publisherType}}).(jvmmessaging.Extractor)
}

func site(class, method, payload string, topics ...string) jvmmessaging.PublishSite {
	return jvmmessaging.PublishSite{Class: class, Method: method, Publisher: publisherType, Payload: payload, Topics: topics, Line: 21}
}

func TestPublishedPayloadResolvedLikeAListenerPayload(t *testing.T) {
	const f = mainJava + "RefundService.java"
	cases := []struct {
		name string
		file jvmmessaging.File
		want []string
	}{
		{"explicit import", jvmmessaging.File{Package: "org.example.orders", Imports: []string{"org.example.events.RefundIssued"},
			Publishes: []jvmmessaging.PublishSite{site("RefundService", "refund", "RefundIssued")}},
			[]string{"message-type org.example.events.RefundIssued (publishes)"}},
		{"same package, no wildcard import", jvmmessaging.File{Package: "org.example.orders",
			Publishes: []jvmmessaging.PublishSite{site("RefundService", "refund", "OrderPlaced")}},
			[]string{"message-type org.example.orders.OrderPlaced (publishes)"}},
		{"payload wrapped in a message envelope", jvmmessaging.File{Package: "org.example.orders",
			Imports:   []string{"org.example.events.RefundIssued", "org.example.broker.Envelope"},
			Publishes: []jvmmessaging.PublishSite{site("RefundService", "refund", "Envelope<RefundIssued>")}},
			[]string{"message-type org.example.events.RefundIssued (publishes)"}},
		{"topic literals travel with the Message type", jvmmessaging.File{Package: "org.example.orders",
			Imports:   []string{"org.example.events.RefundIssued"},
			Publishes: []jvmmessaging.PublishSite{site("RefundService", "refund", "RefundIssued", "refunds", "${app.topic}")}},
			[]string{"message-type org.example.events.RefundIssued [refunds] (publishes)"}},
		{"a type that a wildcard import may supply is unresolved", jvmmessaging.File{Package: "org.example.orders",
			Imports:   []string{"org.example.events.*"},
			Publishes: []jvmmessaging.PublishSite{site("RefundService", "refund", "RefundIssued")}},
			[]string{"unresolved-payload RefundIssued (publishes)"}},
		{"a payload the parser could not type is unresolved", jvmmessaging.File{Package: "org.example.orders",
			Publishes: []jvmmessaging.PublishSite{site("RefundService", "refund", "")}},
			[]string{"unresolved-payload payload sent in RefundService.refund (publishes)"}},
		{"a type parameter is unresolved", jvmmessaging.File{Package: "org.example.orders",
			Publishes: []jvmmessaging.PublishSite{{Class: "RefundService", Method: "refund", Publisher: publisherType, Payload: "T", TypeParams: []string{"T"}, Line: 3}}},
			[]string{"unresolved-payload T (publishes)"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := publishingExtractor(cannedParser{facts: map[string]jvmmessaging.File{src(f): c.file}}).Extract(repo(f), unit)
			if err != nil || !reflect.DeepEqual(uses(got), c.want) {
				t.Errorf("Extract uses = %q, %v, want %q", uses(got), err, c.want)
			}
		})
	}
}

func TestUntypedPublishedPayloadJoinsOnItsTopicLiteralsOrIsNothing(t *testing.T) {
	const f = mainJava + "RawPublisher.java"
	for name, c := range map[string]struct {
		site jvmmessaging.PublishSite
		want []string
	}{
		"literal topic":     {site("RawPublisher", "send", "String", "orders.raw", "${x}"), []string{"topic orders.raw (publishes)"}},
		"no topic literal":  {site("RawPublisher", "send", "String", "${x}"), nil},
		"java.lang payload": {site("RawPublisher", "send", "java.lang.String", "orders.raw"), []string{"topic orders.raw (publishes)"}},
	} {
		t.Run(name, func(t *testing.T) {
			file := jvmmessaging.File{Package: "org.example.orders", Publishes: []jvmmessaging.PublishSite{c.site}}
			got, err := publishingExtractor(cannedParser{facts: map[string]jvmmessaging.File{src(f): file}}).Extract(repo(f), unit)
			if err != nil || !reflect.DeepEqual(uses(got), c.want) {
				t.Errorf("Extract uses = %q, %v, want %q", uses(got), err, c.want)
			}
		})
	}
}

func TestUntypedListenerWithATopicLiteralConsumesTheTopic(t *testing.T) {
	const f = mainJava + "RawListener.java"
	l := listener("RawListener", "on", "String")
	l.Args = map[string][]string{"topics": {"orders.raw"}}
	file := jvmmessaging.File{Package: "org.example.orders", Listeners: []jvmmessaging.Listener{l}}
	got, err := extractor(cannedParser{facts: map[string]jvmmessaging.File{src(f): file}}).Extract(repo(f), unit)
	if err != nil || !reflect.DeepEqual(uses(got), []string{"topic orders.raw"}) || got[0].Uses[0].Direction != domain.Consumes {
		t.Errorf("Extract uses = %q, %v, want the Topic consumed", uses(got), err)
	}
}

func TestPublishSitesInTestSourceAreNotRead(t *testing.T) {
	const f = "src/test/java/org/example/orders/RefundServiceTest.java"
	var calls int
	file := jvmmessaging.File{Package: "org.example.orders", Publishes: []jvmmessaging.PublishSite{site("RefundServiceTest", "t", "TestOnlyEvent")}}
	got, err := publishingExtractor(cannedParser{facts: map[string]jvmmessaging.File{src(f): file}, calls: &calls}).Extract(repo(f), unit)
	if err != nil || len(got) != 0 || calls != 0 {
		t.Errorf("Extract = %q, %v after %d parses, want nothing read from test source", uses(got), err, calls)
	}
}

func TestPublishSitesHonourTheSizeCap(t *testing.T) {
	const f = mainJava + "Big.java"
	tree := repo(f)
	tree.Tree[f] = "// 0123456789"
	e := jvmmessaging.Extractor{NewParser: func() jvmmessaging.Parser { return cannedParser{} }}
	e = e.WithSettings(ports.Settings{"publisherTypes": []any{publisherType}, "maxFileBytes": 4}).(jvmmessaging.Extractor)
	got, err := e.Extract(tree, unit)
	if len(got) != 0 || err == nil {
		t.Errorf("Extract = %q, %v, want the file skipped with a warning", uses(got), err)
	}
}

func TestParserGetsThePublisherTypesOfTheSettingsAndNothingIsReadWithoutAnySetting(t *testing.T) {
	const f = mainJava + "RefundService.java"
	var seen [][]string
	p := cannedParser{facts: map[string]jvmmessaging.File{src(f): {Package: "p"}}, publishers: &seen}
	if _, err := publishingExtractor(p).Extract(repo(f), unit); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || !slices.Equal(seen[0], []string{publisherType}) {
		t.Errorf("Parse publisher types = %q, want [%s] from workspace.yaml", seen, publisherType)
	}
	var calls int
	none := jvmmessaging.Extractor{NewParser: func() jvmmessaging.Parser { return cannedParser{calls: &calls} }}
	if got, err := none.Extract(repo(f), unit); got != nil || err != nil || calls != 0 {
		t.Errorf("Extract with no listener annotation and no publisher type = %v, %v after %d parses, want nothing", got, err, calls)
	}
	if !slices.Contains(jvmmessaging.Extractor{}.SettingKeys(), "publisherTypes") {
		t.Error("SettingKeys lacks publisherTypes")
	}
}

func TestAUnitThatPublishesAndConsumesTheSameTypeKeepsBothUses(t *testing.T) {
	const f = mainJava + "Relay.java"
	e := jvmmessaging.Extractor{NewParser: func() jvmmessaging.Parser {
		return cannedParser{facts: map[string]jvmmessaging.File{src(f): {Package: "org.example.orders",
			Listeners: []jvmmessaging.Listener{listener("Relay", "in", "Event")},
			Publishes: []jvmmessaging.PublishSite{site("Relay", "out", "Event")}}}}
	}}
	e = e.WithSettings(ports.Settings{"listenerAnnotations": []any{listenerAnnotation}, "publisherTypes": []any{publisherType}}).(jvmmessaging.Extractor)
	got, err := e.Extract(repo(f), unit)
	want := []string{"message-type org.example.orders.Event", "message-type org.example.orders.Event (publishes)"}
	if err != nil || !reflect.DeepEqual(uses(got), want) {
		t.Errorf("Extract uses = %q, %v, want %q in a stable order", uses(got), err, want)
	}
}
