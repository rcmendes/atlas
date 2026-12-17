package jvmmessaging_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/adapters/jvmmessaging"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/testutil"
)

// listenerAnnotation is an invented annotation name: the Extractor knows no annotation but the ones its settings name.
const listenerAnnotation = "OnMessage"

// cannedParser stands in for a Java parser build. It reads no Java: it returns the facts a test wrote down for one
// exact source text, so a test checks what the Extractor does with parser facts, not how a parser reads Java.
type cannedParser struct {
	facts map[string]jvmmessaging.File
	errs  map[string]error
	calls *int
	// annotations, when set, collects the annotation list each Parse call was given.
	annotations *[][]string
	// publishers, when set, collects the publisher type list each Parse call was given.
	publishers *[][]string
}

func (p cannedParser) Parse(src []byte, annotations, publisherTypes []string) (jvmmessaging.File, error) {
	if p.publishers != nil {
		*p.publishers = append(*p.publishers, publisherTypes)
	}
	if p.calls != nil {
		*p.calls++
	}
	if p.annotations != nil {
		*p.annotations = append(*p.annotations, annotations)
	}
	if err := p.errs[string(src)]; err != nil {
		return jvmmessaging.File{}, err
	}
	f, ok := p.facts[string(src)]
	if !ok {
		return jvmmessaging.File{}, fmt.Errorf("no canned facts for %q", src)
	}
	return f, nil
}

// repo is a Repository view of Java files by path; each file's text is its own path, so the canned facts are keyed by path.
func repo(paths ...string) testutil.FileTree {
	tree := map[string]string{"pom.xml": "<project/>"}
	for _, p := range paths {
		tree[p] = "// " + p
	}
	return testutil.FileTree{Repo: "acme/shop", Rev: "abc123", Tree: tree}
}

func src(path string) string { return "// " + path }

// unit is the prior Structure-stage fact: one Service unit at the Repository root.
var unit = []domain.UnitFact{{UnitKey: "acme/shop", Path: "", DisplayName: "shop", Kind: domain.Service, Provenance: domain.Extracted,
	Source: domain.Source{Repository: "acme/shop", SHA: "abc123", Extractor: "maven", Location: "pom.xml"}}}

func extractor(p cannedParser) jvmmessaging.Extractor {
	e := jvmmessaging.Extractor{NewParser: func() jvmmessaging.Parser { return p }}
	return e.WithSettings(ports.Settings{"listenerAnnotations": []any{listenerAnnotation}}).(jvmmessaging.Extractor)
}

func listener(class, method string, params ...string) jvmmessaging.Listener {
	return jvmmessaging.Listener{Class: class, Method: method, Annotation: listenerAnnotation, Params: params, Line: 10}
}

const mainJava = "src/main/java/org/example/orders/"

// uses flattens the facts into "kind name [topics]" lines so a test reads what the Map would hold.
func uses(facts []domain.UnitFact) []string {
	var out []string
	for _, f := range facts {
		for _, u := range f.Uses {
			line := string(u.Kind) + " " + u.Name
			if len(u.Topics) > 0 {
				line += " [" + strings.Join(u.Topics, ",") + "]"
			}
			if u.Direction == domain.Publishes {
				line += " (publishes)"
			}
			out = append(out, line)
		}
	}
	return out
}

func TestListenerPayloadResolvedFromItsOwnFilesPackageAndImports(t *testing.T) {
	const f = mainJava + "RefundListener.java"
	cases := []struct {
		name string
		file jvmmessaging.File
		want []string
	}{
		{"explicit import", jvmmessaging.File{Package: "org.example.orders", Imports: []string{"org.example.events.RefundIssued"},
			Listeners: []jvmmessaging.Listener{listener("RefundListener", "on", "RefundIssued")}},
			[]string{"message-type org.example.events.RefundIssued"}},
		{"same package, no wildcard import", jvmmessaging.File{Package: "org.example.orders", Imports: []string{"org.example.events.Other"},
			Listeners: []jvmmessaging.Listener{listener("RefundListener", "on", "OrderPlaced")}},
			[]string{"message-type org.example.orders.OrderPlaced"}},
		{"fully qualified in source", jvmmessaging.File{Package: "org.example.orders", Imports: []string{"org.example.events.*"},
			Listeners: []jvmmessaging.Listener{listener("RefundListener", "on", "org.example.events.RefundIssued")}},
			[]string{"message-type org.example.events.RefundIssued"}},
		{"type declared in the same file, nested", jvmmessaging.File{Package: "org.example.orders", Imports: []string{"org.example.events.*"},
			Types:     []string{"RefundListener", "RefundListener.Payload"},
			Listeners: []jvmmessaging.Listener{listener("RefundListener", "on", "Payload")}},
			[]string{"message-type org.example.orders.RefundListener.Payload"}},
		{"nested type of an imported type", jvmmessaging.File{Package: "org.example.orders", Imports: []string{"org.example.events.Envelope"},
			Listeners: []jvmmessaging.Listener{listener("RefundListener", "on", "Envelope.Refund")}},
			[]string{"message-type org.example.events.Envelope.Refund"}},
		{"payload carried as the last type argument of a wrapper", jvmmessaging.File{Package: "org.example.orders",
			Imports:   []string{"org.example.events.RefundIssued", "org.example.broker.Record"},
			Listeners: []jvmmessaging.Listener{listener("RefundListener", "on", "Record<String, RefundIssued>")}},
			[]string{"message-type org.example.events.RefundIssued"}},
		{"payload is the first parameter, the others are metadata", jvmmessaging.File{Package: "org.example.orders",
			Imports:   []string{"org.example.events.RefundIssued", "org.example.broker.Ack"},
			Listeners: []jvmmessaging.Listener{listener("RefundListener", "on", "RefundIssued", "Ack")}},
			[]string{"message-type org.example.events.RefundIssued"}},
		{"default package", jvmmessaging.File{Listeners: []jvmmessaging.Listener{listener("RefundListener", "on", "RefundIssued")}},
			[]string{"message-type RefundIssued"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := extractor(cannedParser{facts: map[string]jvmmessaging.File{src(f): c.file}})
			got, err := e.Extract(repo(f), unit)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(uses(got), c.want) {
				t.Errorf("Extract uses = %q, want %q", uses(got), c.want)
			}
		})
	}
}

func TestPayloadsThatAreNotMessageTypesAreNeitherUsedNorUnresolved(t *testing.T) {
	const f = mainJava + "RawListener.java"
	for _, payload := range []string{"String", "Object", "long", "byte[]", "java.lang.String", "Map<String, String>"} {
		t.Run(payload, func(t *testing.T) {
			file := jvmmessaging.File{Package: "org.example.orders", Listeners: []jvmmessaging.Listener{listener("RawListener", "on", payload)}}
			got, err := extractor(cannedParser{facts: map[string]jvmmessaging.File{src(f): file}}).Extract(repo(f), unit)
			if err != nil || len(uses(got)) != 0 {
				t.Errorf("Extract(%s payload) = %q, %v, want no use and no error", payload, uses(got), err)
			}
		})
	}
}

func TestListenerTopicsAreTheLiteralsOfTheConfiguredAttributes(t *testing.T) {
	const f = mainJava + "RefundListener.java"
	l := listener("RefundListener", "on", "RefundIssued")
	l.Args = map[string][]string{"topics": {"refunds", "refunds.retry"}, "groupId": {"billing"}, "value": {"${app.topic}"}}
	file := jvmmessaging.File{Package: "org.example.orders", Imports: []string{"org.example.events.RefundIssued"}, Listeners: []jvmmessaging.Listener{l}}
	got, err := extractor(cannedParser{facts: map[string]jvmmessaging.File{src(f): file}}).Extract(repo(f), unit)
	want := []string{"message-type org.example.events.RefundIssued [refunds,refunds.retry]"}
	if err != nil || !reflect.DeepEqual(uses(got), want) {
		t.Errorf("Extract uses = %q, %v, want %q (placeholders and other attributes are no Topic)", uses(got), err, want)
	}
}

func TestUnresolvablePayloadIsAnUnresolvedUseNotARelationship(t *testing.T) {
	const f = mainJava + "RefundListener.java"
	generic := listener("RefundListener", "generic", "T")
	generic.TypeParams = []string{"T"}
	file := jvmmessaging.File{Package: "org.example.orders", Imports: []string{"org.example.events.*"}, Listeners: []jvmmessaging.Listener{
		listener("RefundListener", "wild", "RefundIssued"), generic}}
	got, err := extractor(cannedParser{facts: map[string]jvmmessaging.File{src(f): file}}).Extract(repo(f), unit)
	want := []string{"unresolved-payload RefundIssued", "unresolved-payload T"}
	if err != nil || !reflect.DeepEqual(uses(got), want) {
		t.Errorf("Extract uses = %q, %v, want %q", uses(got), err, want)
	}
}

func TestTestSourceIsIgnored(t *testing.T) {
	prod, test := mainJava+"A.java", "src/test/java/org/example/orders/ATest.java"
	files := map[string]jvmmessaging.File{}
	for _, f := range []string{prod, test, "src/integrationTest/java/B.java", "app/tests/C.java", "src/main/java/DTest.java"} {
		files[src(f)] = jvmmessaging.File{Package: "p", Listeners: []jvmmessaging.Listener{listener("X", "on", "Evt"+strings.ReplaceAll(f, "/", "_"))}}
	}
	calls := 0
	e := extractor(cannedParser{facts: files, calls: &calls})
	got, err := e.Extract(repo(prod, test, "src/integrationTest/java/B.java", "app/tests/C.java", "src/main/java/DTest.java"), unit)
	if err != nil || len(uses(got)) != 1 || calls != 1 {
		t.Errorf("Extract uses = %q (parsed %d files), %v, want only the production file", uses(got), calls, err)
	}
}

func TestNothingIsReadWithoutConfiguredAnnotations(t *testing.T) {
	const f = mainJava + "A.java"
	calls := 0
	e := jvmmessaging.Extractor{NewParser: func() jvmmessaging.Parser { return cannedParser{calls: &calls} }}
	got, err := e.Extract(repo(f), unit)
	if err != nil || len(got) != 0 || calls != 0 {
		t.Errorf("Extract = %v, %v after %d parses, want nothing", got, err, calls)
	}
}

func TestAFileOverTheSizeCapIsSkippedWithAWarning(t *testing.T) {
	const small, big = mainJava + "Small.java", mainJava + "Big.java"
	tree := repo(small)
	tree.Tree[big] = strings.Repeat("x", 2<<20)
	file := jvmmessaging.File{Package: "p", Listeners: []jvmmessaging.Listener{listener("Small", "on", "Evt")}}
	got, err := extractor(cannedParser{facts: map[string]jvmmessaging.File{src(small): file}}).Extract(tree, unit)
	var warns ports.Warnings
	if !errors.As(err, &warns) || len(warns) != 1 || !strings.Contains(warns[0], big) {
		t.Fatalf("Extract error = %v, want one warning naming %s", err, big)
	}
	if !reflect.DeepEqual(uses(got), []string{"message-type p.Evt"}) {
		t.Errorf("Extract uses = %q, want the small file read", uses(got))
	}
}

func TestRepositoryOverItsTimeBudgetIsPartialWithAWarning(t *testing.T) {
	a, b := mainJava+"A.java", mainJava+"B.java"
	files := map[string]jvmmessaging.File{}
	for _, f := range []string{a, b} {
		files[src(f)] = jvmmessaging.File{Package: "p", Listeners: []jvmmessaging.Listener{listener("X", "on", "Evt"+path0(f))}}
	}
	now := time0
	clock := func() time.Time { now = now.Add(40 * time.Second); return now }
	e := extractor(cannedParser{facts: files})
	e.Now = clock
	e = e.WithSettings(ports.Settings{"listenerAnnotations": []any{listenerAnnotation}, "timeBudget": "1m"}).(jvmmessaging.Extractor)
	got, err := e.Extract(repo(a, b), unit)
	var partial ports.Partial
	if !errors.As(err, &partial) || len(partial.Warnings) == 0 || !strings.Contains(partial.Warnings[0], "time budget") {
		t.Fatalf("Extract error = %v, want a Partial naming the time budget", err)
	}
	if len(uses(got)) != 1 {
		t.Errorf("Extract uses = %q, want the file read before the budget ran out", uses(got))
	}
}

func TestWithoutAParserBuildAConfiguredExtractorIsPartialAndSaysSo(t *testing.T) {
	const f = mainJava + "A.java"
	e := jvmmessaging.Extractor{}.WithSettings(ports.Settings{"listenerAnnotations": []any{listenerAnnotation}}).(jvmmessaging.Extractor)
	_, err := e.Extract(repo(f), unit)
	var partial ports.Partial
	if !errors.As(err, &partial) || !strings.Contains(strings.Join(partial.Warnings, ";"), "no Java parser") {
		t.Errorf("Extract error = %v, want a Partial saying no Java parser is built in", err)
	}
	if _, err := e.Extract(repo(), unit); err != nil {
		t.Errorf("Extract of a Repository with no Java = %v, want nil", err)
	}
}

func TestAFileTheParserFailsOnIsSkippedWithAWarningAndASyntaxErrorKeepsItsFacts(t *testing.T) {
	bad, broken := mainJava+"Bad.java", mainJava+"Broken.java"
	file := jvmmessaging.File{Package: "p", SyntaxError: true, Listeners: []jvmmessaging.Listener{listener("Broken", "on", "Evt")}}
	e := extractor(cannedParser{facts: map[string]jvmmessaging.File{src(broken): file}, errs: map[string]error{src(bad): errors.New("boom")}})
	got, err := e.Extract(repo(bad, broken), unit)
	var warns ports.Warnings
	if !errors.As(err, &warns) || len(warns) != 2 || !strings.Contains(warns[0], bad) || !strings.Contains(warns[1], "syntax error") {
		t.Fatalf("Extract error = %v, want a warning for each file", err)
	}
	if !reflect.DeepEqual(uses(got), []string{"message-type p.Evt"}) {
		t.Errorf("Extract uses = %q", uses(got))
	}
}

func TestUsesComeBackSortedWhateverTheOrderTheParserReportedThem(t *testing.T) {
	a, b := mainJava+"A.java", mainJava+"B.java"
	// A unresolved payload comes first in A, then names in reverse; B holds the alphabetically first name.
	files := map[string]jvmmessaging.File{
		src(a): {Package: "p", Listeners: []jvmmessaging.Listener{
			withTypeParam(listener("A", "x", "T"), "T"), listener("A", "y", "Zed"), listener("A", "z", "Mid")}},
		src(b): {Package: "p", Listeners: []jvmmessaging.Listener{listener("B", "x", "Alpha")}},
	}
	got, err := extractor(cannedParser{facts: files}).Extract(repo(a, b), unit)
	want := []string{"message-type p.Alpha", "message-type p.Mid", "message-type p.Zed", "unresolved-payload T"}
	if err != nil || !reflect.DeepEqual(uses(got), want) {
		t.Errorf("Extract uses = %q, %v, want %q", uses(got), err, want)
	}
}

func withTypeParam(l jvmmessaging.Listener, name string) jvmmessaging.Listener {
	l.TypeParams = []string{name}
	return l
}

// unreadableView lists every file of the tree but cannot read the one named in gone, as a file deleted or locked
// between the listing and the read would be.
type unreadableView struct {
	testutil.FileTree
	gone string
}

func (v unreadableView) Read(p string) ([]byte, bool) {
	if p == v.gone {
		return nil, false
	}
	return v.FileTree.Read(p)
}

func TestTheParserIsGivenExactlyTheConfiguredListenerAnnotations(t *testing.T) {
	const f = mainJava + "A.java"
	var seen [][]string
	p := cannedParser{facts: map[string]jvmmessaging.File{src(f): {Package: "p"}}, annotations: &seen}
	e := jvmmessaging.Extractor{NewParser: func() jvmmessaging.Parser { return p }}
	e = e.WithSettings(ports.Settings{"listenerAnnotations": []any{"OnMessage", " Handle ", "com.acme.Subscribe"}}).(jvmmessaging.Extractor)
	if _, err := e.Extract(repo(f), unit); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"OnMessage", "Handle", "com.acme.Subscribe"}}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("Parse annotations = %q, want %q (only the Extractor settings name annotations)", seen, want)
	}
}

func TestAFileThatCannotBeReadIsSkippedWithAWarningNamingIt(t *testing.T) {
	const gone, fine = mainJava + "Gone.java", mainJava + "Fine.java"
	calls := 0
	file := jvmmessaging.File{Package: "p", Listeners: []jvmmessaging.Listener{listener("Fine", "on", "Evt")}}
	e := extractor(cannedParser{facts: map[string]jvmmessaging.File{src(fine): file}, calls: &calls})
	got, err := e.Extract(unreadableView{FileTree: repo(gone, fine), gone: gone}, unit)
	var warns ports.Warnings
	if !errors.As(err, &warns) || len(warns) != 1 || !strings.Contains(warns[0], gone) || !strings.Contains(warns[0], "read") {
		t.Fatalf("Extract error = %v, want one warning naming %s as unreadable", err, gone)
	}
	if calls != 1 || !reflect.DeepEqual(uses(got), []string{"message-type p.Evt"}) {
		t.Errorf("Extract uses = %q after %d parses, want only the readable file parsed and used", uses(got), calls)
	}
}

func TestOrderIsDeterministicWhateverTheFileOrder(t *testing.T) {
	files := map[string]jvmmessaging.File{}
	var paths []string
	for _, n := range []string{"C", "A", "B"} {
		f := mainJava + n + ".java"
		paths = append(paths, f)
		files[src(f)] = jvmmessaging.File{Package: "p", Listeners: []jvmmessaging.Listener{listener(n, "on", "Evt"+n)}}
	}
	got, err := extractor(cannedParser{facts: files}).Extract(repo(paths...), unit)
	want := []string{"message-type p.EvtA", "message-type p.EvtB", "message-type p.EvtC"}
	if err != nil || !reflect.DeepEqual(uses(got), want) {
		t.Errorf("Extract uses = %q, %v, want %q", uses(got), err, want)
	}
}

var time0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func path0(f string) string { return strings.TrimSuffix(f[strings.LastIndex(f, "/")+1:], ".java") }
