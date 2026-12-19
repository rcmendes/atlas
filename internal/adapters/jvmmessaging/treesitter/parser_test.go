package treesitter_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/jvmmessaging"
	"github.com/rcmendes/atlas/internal/adapters/jvmmessaging/treesitter"
)

// The five fixtures are the neutral Java sources of the JVM parser spike (docs/spikes/jvm-parser-build.md), copied
// here as the contract any jvmmessaging.Parser build must meet.
var (
	annotations    = []string{"Listen"}
	publisherTypes = []string{"Publisher"}
)

func parse(t *testing.T, src string, annotations, publisherTypes []string) jvmmessaging.File {
	t.Helper()
	got, err := treesitter.New().Parse([]byte(src), annotations, publisherTypes)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return got
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestParserReadsTheFactsOfTheSpikeFixtures(t *testing.T) {
	want := map[string]jvmmessaging.File{
		"BaseHandler.java": {
			Package:         "example.orders",
			Imports:         []string{"org.example.messaging.Publisher"},
			Types:           []string{"BaseHandler"},
			PublisherFields: []jvmmessaging.PublisherField{{Class: "BaseHandler", Name: "publisher"}},
		},
		"OrderListener.java": {
			Package: "example.orders",
			Imports: []string{"java.util.List", "org.example.messaging.Listen", "org.example.messaging.Record", "example.events.OrderPlaced", "example.events.*"},
			Types:   []string{"OrderListener", "OrderListener.Inner", "OrderListener.Nested"},
			Extends: map[string]string{"OrderListener": "BaseHandler<String>"},
			Listeners: []jvmmessaging.Listener{
				{Class: "OrderListener", Method: "onPlaced", Annotation: "Listen", Params: []string{"OrderPlaced"},
					Args: map[string][]string{"topics": {"orders", "orders-retry"}, "group": {"order-group"}}, Line: 11},
				{Class: "OrderListener", Method: "onRefund", Annotation: "Listen", Params: []string{"Record<String, RefundIssued>", "int"},
					Args: map[string][]string{"topics": {"refunds"}}, Line: 21},
				{Class: "OrderListener", Method: "onShipped", Annotation: "Listen", Params: []string{"List<ShipmentSent>"},
					Args: map[string][]string{"topics": {"shipping"}}, Line: 28},
				{Class: "OrderListener", Method: "onUnknown", Annotation: "Listen", Params: []string{"Mystery"},
					Args: map[string][]string{"topics": {"unknown"}}, Line: 31},
				{Class: "OrderListener.Nested", Method: "onNested", Annotation: "Listen", Params: []string{"NestedEvent"},
					Args: map[string][]string{"topics": {"nested"}}, Line: 40},
			},
		},
		"OrderService.java": {
			Package: "example.orders",
			Imports: []string{"example.events.OrderPlaced", "example.events.OrderCancelled"},
			Types:   []string{"OrderService"},
			Extends: map[string]string{"OrderService": "BaseHandler<String>"},
			// publisher is not declared by OrderService: it may be inherited, so Publisher is empty and Receiver names it.
			Publishes: []jvmmessaging.PublishSite{
				{Class: "OrderService", Method: "place", Receiver: "publisher", Payload: "OrderPlaced", Topics: []string{"orders"}, Line: 8},
				{Class: "OrderService", Method: "place", Receiver: "publisher", Payload: "OrderCancelled", Topics: []string{"cancels"}, Line: 10},
				{Class: "OrderService", Method: "place", Receiver: "publisher", Payload: "", Topics: []string{"raw"}, Line: 11},
			},
		},
		"OrderListenerTest.java": {
			Package: "example.orders",
			Imports: []string{"org.example.messaging.Listen", "example.events.OrderPlaced"},
			Types:   []string{"OrderListenerTest"},
			Listeners: []jvmmessaging.Listener{
				{Class: "OrderListenerTest", Method: "onTest", Annotation: "Listen", Params: []string{"OrderPlaced"},
					Args: map[string][]string{"topics": {"test"}}, Line: 7},
			},
		},
	}
	for name, w := range want {
		t.Run(name, func(t *testing.T) {
			got := parse(t, fixture(t, name), annotations, publisherTypes)
			if !reflect.DeepEqual(got, w) {
				t.Errorf("Parse(%s) =\n %+v\nwant\n %+v", name, got, w)
			}
		})
	}
}

func TestParserFlagsASyntaxErrorAndStillReturnsWhatItRead(t *testing.T) {
	got := parse(t, fixture(t, "Broken.java"), annotations, publisherTypes)
	if !got.SyntaxError {
		t.Error("a source with a syntax error was not flagged")
	}
	if got.Package != "example.orders" {
		t.Errorf("Package = %q, want the package read before the error", got.Package)
	}
}

func TestParserDoesNotFlagACleanSource(t *testing.T) {
	if parse(t, fixture(t, "OrderListener.java"), annotations, publisherTypes).SyntaxError {
		t.Error("a clean source was flagged")
	}
}

func TestParserReportsOnlyTheConfiguredAnnotationsAndPublisherTypes(t *testing.T) {
	const src = `package p;
class A {
    @Listen(topics = "t") void a(X x) {}
    @org.example.Other("u") void b(Y y) {}
    @org.example.Listen("v") void c(Z z) {}
    Outbox box;
    Publisher pub;
}`
	got := parse(t, src, []string{"Other", "Listen"}, []string{"Outbox"})
	var methods []string
	for _, l := range got.Listeners {
		methods = append(methods, l.Method)
	}
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(methods, want) {
		t.Errorf("listeners = %v, want %v (simple and qualified names both match)", methods, want)
	}
	if got.Listeners[1].Annotation != "org.example.Other" || !reflect.DeepEqual(got.Listeners[1].Args, map[string][]string{"value": {"u"}}) {
		t.Errorf("qualified annotation with a lone argument = %+v, want name as written and attribute value", got.Listeners[1])
	}
	if want := []jvmmessaging.PublisherField{{Class: "A", Name: "box"}}; !reflect.DeepEqual(got.PublisherFields, want) {
		t.Errorf("publisher fields = %v, want %v", got.PublisherFields, want)
	}
	none := parse(t, src, nil, nil)
	if len(none.Listeners) != 0 || len(none.PublisherFields) != 0 || len(none.Publishes) != 0 {
		t.Errorf("nothing configured, but got %+v", none)
	}
}

func TestParserTypesAPublishReceiverByItsDeclaration(t *testing.T) {
	const src = `package p;
class A<T> {
    private final Outbox box;
    private Other other;
    <U> void send(Outbox param, U u) {
        box.send("a", new Ev1());
        param.send("b", new Ev2<>(1));
        Outbox local = make();
        local.send("c", u);
        other.send("d", new Ev3());
        this.box.send("e", "text");
        Util.log("f");
        box.flush();
    }
}`
	got := parse(t, src, nil, []string{"Outbox"})
	var gotSites [][4]string
	for _, s := range got.Publishes {
		gotSites = append(gotSites, [4]string{s.Publisher, s.Receiver, s.Payload, join(s.Topics)})
	}
	want := [][4]string{
		{"Outbox", "", "Ev1", "a"},
		{"Outbox", "", "Ev2", "b"},
		{"Outbox", "", "U", "c"},
		{"Outbox", "", "String", "e"},
	}
	if !reflect.DeepEqual(gotSites, want) {
		t.Errorf("publish sites = %v, want %v (a Other receiver, a type-name receiver and a call without arguments are no site)", gotSites, want)
	}
	if !reflect.DeepEqual(got.Publishes[2].TypeParams, []string{"T", "U"}) {
		t.Errorf("TypeParams = %v, want class and method type parameters", got.Publishes[2].TypeParams)
	}
}

func join(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += ","
		}
		out += v
	}
	return out
}

func TestParserReportsAnUndeclaredReceiverOnlyWhereItMayBeInherited(t *testing.T) {
	const src = `package p;
class Plain {
    void m() { log.info("x"); }
}
class Child extends Base<String> {
    void m() { log.info("x", new Ev()); }
}`
	got := parse(t, src, nil, []string{"Outbox"})
	if len(got.Publishes) != 1 || got.Publishes[0].Class != "Child" || got.Publishes[0].Receiver != "log" || got.Publishes[0].Publisher != "" {
		t.Errorf("publish sites = %+v, want only Child's call on log, left for the Extractor to follow up the superclass chain", got.Publishes)
	}
}

func TestParserTakesTheNonLiteralArgumentAsThePayloadWhateverItsPosition(t *testing.T) {
	const src = `package p;
class A {
    Publisher publisher;
    void m(Ev ev) {
        publisher.send(ev, "orders");
        publisher.send("audit", ev, "audit-retry");
    }
}`
	got := parse(t, src, nil, []string{"Publisher"})
	if len(got.Publishes) != 2 {
		t.Fatalf("publish sites = %+v, want 2", got.Publishes)
	}
	for i, wantTopics := range [][]string{{"orders"}, {"audit", "audit-retry"}} {
		if s := got.Publishes[i]; s.Payload != "Ev" || !reflect.DeepEqual(s.Topics, wantTopics) {
			t.Errorf("site %d = payload %q topics %v, want payload Ev topics %v", i, s.Payload, s.Topics, wantTopics)
		}
	}
}

func TestParserPrefersATypedArgumentOverHeadersFlagsAndTopicConstants(t *testing.T) {
	const src = `package p;
class A {
    Publisher publisher;
    void m(Ev ev) {
        Cmd command = Cmd.newBuilder().setId(1).build();
        publisher.publish(Topics.CMD, command, Map.of("key", "1"));
        publisher.publish(Topics.EV, ev, false);
        publisher.publish(Topics.BUILT, Built.newBuilder().setId(1).build());
        publisher.publish(Topics.RAW, compute(), 3);
    }
}`
	got := parse(t, src, nil, []string{"Publisher"})
	var payloads []string
	for _, s := range got.Publishes {
		payloads = append(payloads, s.Payload)
	}
	if want := []string{"Cmd", "Ev", "Built", ""}; !reflect.DeepEqual(payloads, want) {
		t.Errorf("payloads = %q, want %q (a headers map, a flag and a topic constant are no payload; a builder chain is its type)", payloads, want)
	}
}

func TestParserMatchesAQualifiedConfiguredAnnotationByItsSimpleNameInSource(t *testing.T) {
	const src = `package p;
import org.example.Listen;
class A {
    @Listen("t") void a(X x) {}
}`
	got := parse(t, src, []string{"org.example.Listen"}, nil)
	if len(got.Listeners) != 1 || got.Listeners[0].Method != "a" || got.Listeners[0].Annotation != "Listen" {
		t.Errorf("listeners = %+v, want a (annotation as written: Listen) for the configured org.example.Listen", got.Listeners)
	}
}

func TestParserResolvesThisFieldToTheFieldEvenWhenALocalShadowsIt(t *testing.T) {
	const src = `package p;
class A {
    Outbox box;
    void m() {
        Other box = make();
        this.box.send("a", new Ev());
        box.send("b", new Ev());
    }
}`
	got := parse(t, src, nil, []string{"Outbox"})
	if len(got.Publishes) != 1 || got.Publishes[0].Publisher != "Outbox" || !reflect.DeepEqual(got.Publishes[0].Topics, []string{"a"}) {
		t.Errorf("publish sites = %+v, want only this.box (the field, Outbox); the bare box is the Other local", got.Publishes)
	}
}

func TestParserLeavesStaticImportsOutOfImports(t *testing.T) {
	const src = `package p;
import static org.example.Util.helper;
import static org.example.Util.*;
import org.example.Foo;
class A {}`
	got := parse(t, src, nil, nil)
	if want := []string{"org.example.Foo"}; !reflect.DeepEqual(got.Imports, want) {
		t.Errorf("Imports = %v, want %v", got.Imports, want)
	}
}

func TestParserTypesPublishReceiversDeclaredByEveryKindOfLocalBinding(t *testing.T) {
	tests := map[string]string{
		"enhanced for variable":        `for (Outbox r : boxes) { r.send("t", new Ev()); }`,
		"try-with-resources resource":  `try (Outbox r = open()) { r.send("t", new Ev()); }`,
		"var resource from a creation": `try (var r = new Outbox()) { r.send("t", new Ev()); }`,
		"instanceof pattern variable":  `if (o instanceof Outbox r) { r.send("t", new Ev()); }`,
		"typed lambda parameter":       `boxes.forEach((Outbox r) -> r.send("t", new Ev()));`,
		"enhanced for over a var":      `for (var r : boxes) { r.send("t", new Ev()); }`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			src := "package p;\nclass A {\n    void m(Object o) {\n        " + body + "\n    }\n}"
			got := parse(t, src, nil, []string{"Outbox"})
			if name == "enhanced for over a var" {
				if len(got.Publishes) != 0 {
					t.Errorf("publish sites = %+v, want none: a var has no declared type", got.Publishes)
				}
				return
			}
			if len(got.Publishes) != 1 || got.Publishes[0].Publisher != "Outbox" || got.Publishes[0].Receiver != "" || got.Publishes[0].Payload != "Ev" {
				t.Errorf("publish sites = %+v, want one on a declared Outbox with payload Ev", got.Publishes)
			}
		})
	}
}

func TestParserDoesNotReportALocalBindingAsAnUndeclaredReceiver(t *testing.T) {
	tests := map[string]string{
		"untyped lambda parameter":       `boxes.forEach(e -> e.send(new Ev()));`,
		"inferred lambda parameters":     `boxes.forEach((e, f) -> f.send(new Ev()));`,
		"catch parameter":                `try { run(); } catch (RuntimeException e) { e.send(new Ev()); }`,
		"multi-catch parameter":          `try { run(); } catch (IOException | RuntimeException e) { e.send(new Ev()); }`,
		"enhanced for over a var":        `for (var e : boxes) { e.send(new Ev()); }`,
		"instanceof pattern of non-pub.": `if (o instanceof Other e) { e.send(new Ev()); }`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			src := "package p;\nclass Child extends Base {\n    void m(Object o, Object boxes) {\n        " + body + "\n    }\n}"
			if got := parse(t, src, nil, []string{"Outbox"}); len(got.Publishes) != 0 {
				t.Errorf("publish sites = %+v, want none: the receiver is a local, not an inherited field", got.Publishes)
			}
		})
	}
	const inherited = "package p;\nclass Child extends Base {\n    void m() { e.send(new Ev()); }\n}"
	if got := parse(t, inherited, nil, []string{"Outbox"}); len(got.Publishes) != 1 || got.Publishes[0].Receiver != "e" {
		t.Errorf("publish sites = %+v, want the undeclared e still reported when no local binds it", got.Publishes)
	}
}
