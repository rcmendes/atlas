package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/jvmmessaging"
)

const (
	publishMain = "src/main/java/org/example/orders/OrderPublisher.java"
	publishTest = "src/test/java/org/example/orders/OrderPublisherTest.java"
	consumeMain = "src/main/java/org/example/billing/BillingListener.java"
)

// publishScan scans two Services, orders (which publishes) and billing (which listens), with the canned parser.
func publishScan(t *testing.T) (mapJSON, stderr, root, ws string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	old := jvmParser
	jvmParser = func() jvmmessaging.Parser {
		return cannedJava{
			"orders publisher": {Package: "org.example.orders", Imports: []string{"org.example.events.OrderPlaced"},
				Publishes: []jvmmessaging.PublishSite{
					{Class: "OrderPublisher", Method: "place", Publisher: "Outbox", Payload: "OrderPlaced", Topics: []string{"orders-out"}, Line: 20},
					{Class: "OrderPublisher", Method: "audit", Publisher: "Outbox", Payload: "String", Topics: []string{"audit.raw"}, Line: 30},
					{Class: "OrderPublisher", Method: "mystery", Publisher: "Outbox", Payload: "", Line: 40}}},
			"orders test": {Package: "org.example.orders", Publishes: []jvmmessaging.PublishSite{
				{Class: "OrderPublisherTest", Method: "t", Publisher: "Outbox", Payload: "TestOnlyEvent", Line: 5}}},
			"billing listener": {Package: "org.example.billing", Imports: []string{"org.example.events.OrderPlaced"},
				Listeners: []jvmmessaging.Listener{
					{Class: "BillingListener", Method: "onOrder", Annotation: "OnMessage", Params: []string{"OrderPlaced"}, Args: map[string][]string{"topics": {"billing-in"}}, Line: 12},
					{Class: "BillingListener", Method: "onAudit", Annotation: "OnMessage", Params: []string{"String"}, Args: map[string][]string{"topics": {"audit.raw"}}, Line: 18}}},
		}
	}
	t.Cleanup(func() { jvmParser = old })
	withTerminalStderr(t)
	root, ws = t.TempDir(), t.TempDir()
	summaryClone(t, root, "orders", map[string]string{"Cargo.toml": "[package]\nname = \"orders\"\n", "Dockerfile": "FROM scratch\n",
		publishMain: "orders publisher", publishTest: "orders test"})
	summaryClone(t, root, "billing", map[string]string{"Cargo.toml": "[package]\nname = \"billing\"\n", "Dockerfile": "FROM scratch\n",
		consumeMain: "billing listener"})
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n      - url: git@github.com:acme/billing.git\n"+
		"extractors:\n  jvmmessaging:\n    listenerAnnotations: [OnMessage]\n    publisherTypes: [Outbox]\n")
	var errb bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &errb); code != 0 {
		t.Fatalf("scan exit %d:\n%s", code, errb.String())
	}
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw), errb.String(), root, ws
}

type publishUnit struct {
	Key               string
	PublishesConsumes []struct {
		Name, Provenance, Direction, JoinKey string
		Source                               struct{ Location string }
	}
	UsedInterfaces []struct{ Kind, Name, Direction string }
	UnresolvedUses []struct{ Name, Kind string }
}

func publishUnits(t *testing.T, m string) map[string]publishUnit {
	t.Helper()
	var doc struct{ Units []publishUnit }
	if err := json.Unmarshal([]byte(m), &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]publishUnit{}
	for _, u := range doc.Units {
		out[u.Key] = u
	}
	return out
}

func TestScanJoinsPublisherAndConsumerServicesOnTheirSharedMessageTypeAndOnTheTopicOfUntypedMessages(t *testing.T) {
	m, _, _, _ := publishScan(t)
	units := publishUnits(t, m)
	lines := func(key string) []string {
		var out []string
		for _, r := range units[key].PublishesConsumes {
			out = append(out, r.Name+" "+r.Direction+" "+r.JoinKey+" "+r.Provenance)
		}
		return out
	}
	if got, want := lines("acme/orders"), []string{"audit.raw publishes topic Extracted", "org.example.events.OrderPlaced publishes message-type Extracted"}; !reflect.DeepEqual(got, want) {
		t.Errorf("orders publishesConsumes = %q, want %q", got, want)
	}
	if got, want := lines("acme/billing"), []string{"audit.raw consumes topic Extracted", "org.example.events.OrderPlaced consumes message-type Extracted"}; !reflect.DeepEqual(got, want) {
		t.Errorf("billing publishesConsumes = %q, want %q (billing's Topic is billing-in, orders' is orders-out: the type joins them)", got, want)
	}
	if r := units["acme/orders"].PublishesConsumes[1]; r.Source.Location != publishMain {
		t.Errorf("orders relationship source = %q, want %q", r.Source.Location, publishMain)
	}
}

func TestScanListsAPublishedMessageTypeAsUsedAndAnUnresolvedPublishSiteAsAnUnresolvedUse(t *testing.T) {
	m, _, _, _ := publishScan(t)
	o := publishUnits(t, m)["acme/orders"]
	if len(o.UsedInterfaces) != 1 || o.UsedInterfaces[0].Name != "org.example.events.OrderPlaced" || o.UsedInterfaces[0].Direction != "publishes" {
		t.Errorf("orders usedInterfaces = %+v, want OrderPlaced published", o.UsedInterfaces)
	}
	if len(o.UnresolvedUses) != 1 || o.UnresolvedUses[0].Kind != "message-type" || !strings.Contains(o.UnresolvedUses[0].Name, "OrderPublisher.mystery") {
		t.Errorf("orders unresolvedUses = %+v, want the untyped publish site", o.UnresolvedUses)
	}
	if strings.Contains(m, "TestOnlyEvent") {
		t.Error("a publish site in test source reached the Map")
	}
}

func TestScanSummaryCountsPublishesConsumesJoinedOnTheMessageType(t *testing.T) {
	_, errOut, _, _ := publishScan(t)
	if want := "Publishes / Consumes: 2 joined on message-type, 2 joined on topic.\n"; !strings.Contains(errOut, want) {
		t.Errorf("summary lacks %q:\n%s", want, errOut)
	}
}

func TestScanOfAnUnchangedPublishFixtureProducesNoDiff(t *testing.T) {
	first, _, root, ws := publishScan(t)
	var errb bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &errb); code != 0 {
		t.Fatalf("second scan exit %d:\n%s", code, errb.String())
	}
	second, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	if first != string(second) {
		t.Error("two scans of the same SHAs differ")
	}
}
