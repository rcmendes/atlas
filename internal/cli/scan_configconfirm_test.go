package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/jvmmessaging"
)

// configScan scans the publishScan Services beside a deploy Repository holding their Topic ACL files. orders' ACL lists
// audit.raw and ghost.topic for writing, not orders-out, the Topic its typed OrderPlaced is published on; billing's ACL
// lists audit.raw and billing-in for reading.
func configScan(t *testing.T) (mapJSON, stderr, ws string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	old := jvmParser
	jvmParser = func() jvmmessaging.Parser {
		return cannedJava{
			"orders publisher": {Package: "org.example.orders", Imports: []string{"org.example.events.OrderPlaced"},
				Publishes: []jvmmessaging.PublishSite{
					{Class: "OrderPublisher", Method: "place", Publisher: "Outbox", Payload: "OrderPlaced", Topics: []string{"orders-out"}, Line: 20},
					{Class: "OrderPublisher", Method: "audit", Publisher: "Outbox", Payload: "String", Topics: []string{"audit.raw"}, Line: 30}}},
			"billing listener": {Package: "org.example.billing", Imports: []string{"org.example.events.OrderPlaced"},
				Listeners: []jvmmessaging.Listener{
					{Class: "BillingListener", Method: "onOrder", Annotation: "OnMessage", Params: []string{"OrderPlaced"}, Args: map[string][]string{"topics": {"billing-in"}}, Line: 12},
					{Class: "BillingListener", Method: "onAudit", Annotation: "OnMessage", Params: []string{"String"}, Args: map[string][]string{"topics": {"audit.raw"}}, Line: 18}}},
		}
	}
	t.Cleanup(func() { jvmParser = old })
	withTerminalStderr(t)
	root, ws := t.TempDir(), t.TempDir()
	summaryClone(t, root, "orders", map[string]string{"Cargo.toml": "[package]\nname = \"orders\"\n", "Dockerfile": "FROM scratch\n", publishMain: "orders publisher"})
	summaryClone(t, root, "billing", map[string]string{"Cargo.toml": "[package]\nname = \"billing\"\n", "Dockerfile": "FROM scratch\n", consumeMain: "billing listener"})
	summaryClone(t, root, "platform-deploy", map[string]string{
		"acls/orders.yaml":  "writes: [audit.raw, ghost.topic]\n",
		"acls/billing.yaml": "reads: [audit.raw, billing-in]\n",
	})
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n      - url: git@github.com:acme/billing.git\n      - url: git@github.com:acme/platform-deploy.git\n"+
		"extractors:\n  jvmmessaging:\n    listenerAnnotations: [OnMessage]\n    publisherTypes: [Outbox]\n"+
		"conventions:\n  - name: acls\n    kind: topic-acl\n    file: \"acls/{unit}.yaml\"\n    fields: {read: reads, write: writes}\n")
	var errb bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &errb); code != 0 {
		t.Fatalf("scan exit %d:\n%s", code, errb.String())
	}
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw), errb.String(), ws
}

func TestScanAnnotatesSourceRelationshipsWithTheirConfigurationStatus(t *testing.T) {
	m, _, _ := configScan(t)
	var doc struct {
		Units []struct {
			Key               string
			PublishesConsumes []struct{ Name, Provenance, Direction, JoinKey, Configuration string }
		}
	}
	if err := json.Unmarshal([]byte(m), &doc); err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, u := range doc.Units {
		for _, r := range u.PublishesConsumes {
			got[u.Key] = append(got[u.Key], r.Name+" "+r.Direction+" "+r.Provenance+" ["+r.Configuration+"]")
		}
	}
	want := map[string][]string{
		"acme/orders": {"audit.raw publishes Extracted [confirmed]", "ghost.topic publishes Inferred []",
			"org.example.events.OrderPlaced publishes Extracted [mismatch]"},
		"acme/billing": {"audit.raw consumes Extracted [confirmed]", "billing-in consumes Inferred []",
			"org.example.events.OrderPlaced consumes Extracted [confirmed]"},
	}
	for unit, lines := range want {
		if strings.Join(got[unit], "|") != strings.Join(lines, "|") {
			t.Errorf("%s publishesConsumes = %q, want %q", unit, got[unit], lines)
		}
	}
}

func TestScanUnitFilesShowTheConfirmationAndTheMismatchWarning(t *testing.T) {
	_, _, ws := configScan(t)
	orders, err := os.ReadFile(filepath.Join(ws, "units", "acme__orders.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Topic `audit.raw` (Extracted) publishes, joined on topic - confirmed by configuration",
		"Message type `org.example.events.OrderPlaced` (Extracted) publishes, joined on message-type - mismatch: configuration does not list it",
		"Topic `ghost.topic` (Inferred) publishes, joined on topic\n",
	} {
		if !strings.Contains(string(orders), want) {
			t.Errorf("orders Unit file lacks %q:\n%s", want, orders)
		}
	}
}

func TestScanSummaryCountsConfigurationConfirmationsAndMismatches(t *testing.T) {
	_, errOut, _ := configScan(t)
	if want := "Configuration: 3 confirmed, 1 mismatched.\n"; !strings.Contains(errOut, want) {
		t.Errorf("summary lacks %q:\n%s", want, errOut)
	}
}

func TestScanSummaryOmitsTheConfigurationLineWhenNoSourceRelationshipIsAnnotated(t *testing.T) {
	_, errOut, _, _ := publishScan(t)
	if strings.Contains(errOut, "Configuration:") {
		t.Errorf("no ACL names a Unit, yet the summary has a Configuration line:\n%s", errOut)
	}
}
