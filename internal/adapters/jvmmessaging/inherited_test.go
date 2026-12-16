package jvmmessaging_test

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/adapters/jvmmessaging"
)

// inheritedSite is a call on a receiver the parser could not find declared in the calling class: the publisher may be
// a field of a superclass.
func inheritedSite(class, method, receiver, payload string) jvmmessaging.PublishSite {
	return jvmmessaging.PublishSite{Class: class, Method: method, Receiver: receiver, Payload: payload, Line: 30}
}

func extractInherited(t *testing.T, files map[string]jvmmessaging.File) ([]string, error) {
	t.Helper()
	facts := map[string]jvmmessaging.File{}
	var paths []string
	for p, f := range files {
		facts[src(p)] = f
		paths = append(paths, p)
	}
	got, err := publishingExtractor(cannedParser{facts: facts}).Extract(repo(paths...), unit)
	return uses(got), err
}

const (
	orders = "org.example.orders"
	base   = mainJava + "BaseService.java"
	mid    = mainJava + "MidService.java"
	leaf   = mainJava + "RefundService.java"
)

func baseFile() jvmmessaging.File {
	return jvmmessaging.File{Package: orders, Types: []string{"BaseService"},
		PublisherFields: []jvmmessaging.PublisherField{{Class: "BaseService", Name: "outbox"}}}
}

func TestPublisherFieldDeclaredInASuperclassInAnotherFilePublishes(t *testing.T) {
	got, err := extractInherited(t, map[string]jvmmessaging.File{
		base: baseFile(),
		leaf: {Package: orders, Imports: []string{"org.example.events.RefundIssued"}, Types: []string{"RefundService"},
			Extends:   map[string]string{"RefundService": "BaseService"},
			Publishes: []jvmmessaging.PublishSite{inheritedSite("RefundService", "refund", "outbox", "RefundIssued")}},
	})
	want := []string{"message-type org.example.events.RefundIssued (publishes)"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Extract uses = %q, %v, want %q", got, err, want)
	}
}

func TestPublisherFieldFoundThroughAMultiLevelChain(t *testing.T) {
	got, err := extractInherited(t, map[string]jvmmessaging.File{
		base: baseFile(),
		mid:  {Package: orders, Types: []string{"MidService"}, Extends: map[string]string{"MidService": "BaseService"}},
		leaf: {Package: orders, Imports: []string{"org.example.events.RefundIssued"}, Types: []string{"RefundService"},
			Extends:   map[string]string{"RefundService": "MidService"},
			Publishes: []jvmmessaging.PublishSite{inheritedSite("RefundService", "refund", "outbox", "RefundIssued")}},
	})
	want := []string{"message-type org.example.events.RefundIssued (publishes)"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Extract uses = %q, %v, want %q", got, err, want)
	}
}

func TestSuperclassImportedFromAnotherPackageIsFound(t *testing.T) {
	const other = "src/main/java/org/example/shared/SharedBase.java"
	got, err := extractInherited(t, map[string]jvmmessaging.File{
		other: {Package: "org.example.shared", Types: []string{"SharedBase"},
			PublisherFields: []jvmmessaging.PublisherField{{Class: "SharedBase", Name: "outbox"}}},
		leaf: {Package: orders, Imports: []string{"org.example.shared.SharedBase", "org.example.events.RefundIssued"}, Types: []string{"RefundService"},
			Extends:   map[string]string{"RefundService": "SharedBase"},
			Publishes: []jvmmessaging.PublishSite{inheritedSite("RefundService", "refund", "outbox", "RefundIssued")}},
	})
	want := []string{"message-type org.example.events.RefundIssued (publishes)"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Extract uses = %q, %v, want %q", got, err, want)
	}
}

func TestSuperclassOutsideTheRepositoryIsAnUnresolvedUse(t *testing.T) {
	got, err := extractInherited(t, map[string]jvmmessaging.File{
		leaf: {Package: orders, Imports: []string{"com.vendor.lib.VendorBase", "org.example.events.RefundIssued"}, Types: []string{"RefundService"},
			Extends:   map[string]string{"RefundService": "VendorBase"},
			Publishes: []jvmmessaging.PublishSite{inheritedSite("RefundService", "refund", "outbox", "RefundIssued")}},
	})
	want := []string{"unresolved-payload publisher outbox inherited by RefundService.refund (publishes)"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Extract uses = %q, %v, want %q", got, err, want)
	}
}

func TestChainThatLeavesTheRepositoryHalfwayIsAnUnresolvedUse(t *testing.T) {
	got, err := extractInherited(t, map[string]jvmmessaging.File{
		mid: {Package: orders, Imports: []string{"com.vendor.lib.VendorBase"}, Types: []string{"MidService"},
			Extends: map[string]string{"MidService": "VendorBase"}},
		leaf: {Package: orders, Imports: []string{"org.example.events.RefundIssued"}, Types: []string{"RefundService"},
			Extends:   map[string]string{"RefundService": "MidService"},
			Publishes: []jvmmessaging.PublishSite{inheritedSite("RefundService", "refund", "outbox", "RefundIssued")}},
	})
	want := []string{"unresolved-payload publisher outbox inherited by RefundService.refund (publishes)"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Extract uses = %q, %v, want %q", got, err, want)
	}
}

func TestCallOnAReceiverThatNoSuperclassInTheChainDeclaresIsNotAPublish(t *testing.T) {
	got, err := extractInherited(t, map[string]jvmmessaging.File{
		base: {Package: orders, Types: []string{"BaseService"}},
		leaf: {Package: orders, Types: []string{"RefundService"},
			Extends:   map[string]string{"RefundService": "BaseService"},
			Publishes: []jvmmessaging.PublishSite{inheritedSite("RefundService", "refund", "logger", "RefundIssued")}},
	})
	if err != nil || len(got) != 0 {
		t.Errorf("Extract uses = %q, %v, want nothing: the chain ends inside the Repository without a publisher field", got, err)
	}
}

func TestCyclicChainEndsAsAnUnresolvedUse(t *testing.T) {
	got, err := extractInherited(t, map[string]jvmmessaging.File{
		base: {Package: orders, Types: []string{"BaseService"}, Extends: map[string]string{"BaseService": "RefundService"}},
		leaf: {Package: orders, Imports: []string{"org.example.events.RefundIssued"}, Types: []string{"RefundService"},
			Extends:   map[string]string{"RefundService": "BaseService"},
			Publishes: []jvmmessaging.PublishSite{inheritedSite("RefundService", "refund", "outbox", "RefundIssued")}},
	})
	want := []string{"unresolved-payload publisher outbox inherited by RefundService.refund (publishes)"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Extract uses = %q, %v, want %q", got, err, want)
	}
}

func TestVeryDeepChainEndsWithoutStallingTheScan(t *testing.T) {
	const depth = 5000
	files := map[string]jvmmessaging.File{}
	for i := 0; i < depth; i++ {
		name := fmt.Sprintf("C%d", i)
		f := jvmmessaging.File{Package: orders, Types: []string{name}, Extends: map[string]string{name: fmt.Sprintf("C%d", i+1)}}
		if i == 0 {
			f.Publishes = []jvmmessaging.PublishSite{inheritedSite(name, "go", "outbox", "Event")}
		}
		files[mainJava+name+".java"] = f
	}
	files[mainJava+fmt.Sprintf("C%d.java", depth)] = jvmmessaging.File{Package: orders, Types: []string{fmt.Sprintf("C%d", depth)},
		PublisherFields: []jvmmessaging.PublisherField{{Class: fmt.Sprintf("C%d", depth), Name: "outbox"}}}
	start := time.Now()
	got, err := extractInherited(t, files)
	want := []string{"unresolved-payload publisher outbox inherited by C0.go (publishes)"}
	if err != nil || !reflect.DeepEqual(got, want) || time.Since(start) > 10*time.Second {
		t.Errorf("Extract uses = %q, %v in %s, want %q quickly", got, err, time.Since(start), want)
	}
}

func TestMiddleClassInAnotherPackageResolvesItsSuperclassFromItsOwnImports(t *testing.T) {
	got, err := extractInherited(t, map[string]jvmmessaging.File{
		"src/main/java/org/example/shared/SharedBase.java": {Package: "org.example.shared", Types: []string{"SharedBase"},
			PublisherFields: []jvmmessaging.PublisherField{{Class: "SharedBase", Name: "outbox"}}},
		"src/main/java/org/example/mid/MidService.java": {Package: "org.example.mid", Imports: []string{"org.example.shared.SharedBase"},
			Types: []string{"MidService"}, Extends: map[string]string{"MidService": "SharedBase"}},
		leaf: {Package: orders, Imports: []string{"org.example.mid.MidService", "org.example.events.RefundIssued"}, Types: []string{"RefundService"},
			Extends:   map[string]string{"RefundService": "MidService"},
			Publishes: []jvmmessaging.PublishSite{inheritedSite("RefundService", "refund", "outbox", "RefundIssued")}},
	})
	want := []string{"message-type org.example.events.RefundIssued (publishes)"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Extract uses = %q, %v, want %q: the middle class's own imports resolve the base, not the leaf's", got, err, want)
	}
}

func TestFieldOfANestedOrSiblingClassInTheSuperclassFileIsNotInherited(t *testing.T) {
	got, err := extractInherited(t, map[string]jvmmessaging.File{
		base: {Package: orders, Types: []string{"BaseService", "BaseService.Audit", "Sibling"},
			PublisherFields: []jvmmessaging.PublisherField{{Class: "BaseService.Audit", Name: "outbox"}, {Class: "Sibling", Name: "outbox"}}},
		leaf: {Package: orders, Types: []string{"RefundService"},
			Extends:   map[string]string{"RefundService": "BaseService"},
			Publishes: []jvmmessaging.PublishSite{inheritedSite("RefundService", "refund", "outbox", "RefundIssued")}},
	})
	if err != nil || len(got) != 0 {
		t.Errorf("Extract uses = %q, %v, want nothing: only a field of the superclass itself is inherited", got, err)
	}
}

func TestCycleThatTheLeafIsNotPartOfEndsAsAnUnresolvedUse(t *testing.T) {
	got, err := extractInherited(t, map[string]jvmmessaging.File{
		mainJava + "A.java": {Package: orders, Types: []string{"A"}, Extends: map[string]string{"A": "B"}},
		mainJava + "B.java": {Package: orders, Types: []string{"B"}, Extends: map[string]string{"B": "A"}},
		leaf: {Package: orders, Types: []string{"RefundService"},
			Extends:   map[string]string{"RefundService": "A"},
			Publishes: []jvmmessaging.PublishSite{inheritedSite("RefundService", "refund", "outbox", "RefundIssued")}},
	})
	want := []string{"unresolved-payload publisher outbox inherited by RefundService.refund (publishes)"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Extract uses = %q, %v, want %q", got, err, want)
	}
}

func TestClassThatExtendsItselfEndsAsAnUnresolvedUse(t *testing.T) {
	got, err := extractInherited(t, map[string]jvmmessaging.File{
		leaf: {Package: orders, Types: []string{"RefundService"},
			Extends:   map[string]string{"RefundService": "RefundService"},
			Publishes: []jvmmessaging.PublishSite{inheritedSite("RefundService", "refund", "outbox", "RefundIssued")}},
	})
	want := []string{"unresolved-payload publisher outbox inherited by RefundService.refund (publishes)"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Extract uses = %q, %v, want %q", got, err, want)
	}
}

// chainOf builds C0 (the calling class) extending C1 ... extending C<superclasses>, and puts the publisher field
// in the last one: it is reached after exactly that many hops.
func chainOf(superclasses int) map[string]jvmmessaging.File {
	files := map[string]jvmmessaging.File{}
	for i := 0; i <= superclasses; i++ {
		name := fmt.Sprintf("C%d", i)
		f := jvmmessaging.File{Package: orders, Types: []string{name}}
		if i < superclasses {
			f.Extends = map[string]string{name: fmt.Sprintf("C%d", i+1)}
		} else {
			f.PublisherFields = []jvmmessaging.PublisherField{{Class: name, Name: "outbox"}}
		}
		if i == 0 {
			f.Imports = []string{"org.example.events.Event"}
			f.Publishes = []jvmmessaging.PublishSite{inheritedSite(name, "go", "outbox", "Event")}
		}
		files[mainJava+name+".java"] = f
	}
	return files
}

func TestChainOfSixtyFourSuperclassesResolvesAndSixtyFiveDoesNot(t *testing.T) {
	got, err := extractInherited(t, chainOf(64))
	want := []string{"message-type org.example.events.Event (publishes)"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("64 superclasses: Extract uses = %q, %v, want %q", got, err, want)
	}
	got, err = extractInherited(t, chainOf(65))
	want = []string{"unresolved-payload publisher outbox inherited by C0.go (publishes)"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("65 superclasses: Extract uses = %q, %v, want %q", got, err, want)
	}
}
