package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/jvmmessaging"
	"github.com/rcmendes/atlas/internal/scan"
)

// cannedJava stands in for a Java parser build: it reads no Java and returns the facts written for one source text.
type cannedJava map[string]jvmmessaging.File

// parsedWith collects the annotation list each canned Parse call was given; messagingScan resets it.
var parsedWith [][]string

func (c cannedJava) Parse(src []byte, annotations, publisherTypes []string) (jvmmessaging.File, error) {
	parsedWith = append(parsedWith, annotations)
	if f, ok := c[string(src)]; ok {
		return f, nil
	}
	return jvmmessaging.File{}, fmt.Errorf("no canned facts")
}

const (
	messagingMain = "src/main/java/org/example/orders/RefundListener.java"
	messagingTest = "src/test/java/org/example/orders/RefundListenerTest.java"
	messagingPom  = "[package]\nname = \"orders\"\n"
)

func messagingListener(method, param string, topics ...string) jvmmessaging.Listener {
	return jvmmessaging.Listener{Class: "RefundListener", Method: method, Annotation: "OnMessage", Params: []string{param},
		Args: map[string][]string{"topics": topics}, Line: 12}
}

// messagingScan scans a Repository of one Service unit holding the main and the test listener files, with the
// jvmmessaging settings given, and returns the Map text and what stderr held. The parser is the canned one.
func messagingScan(t *testing.T, settings string) (mapJSON, stderr, root, ws string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	old := jvmParser
	parsedWith = nil
	jvmParser = func() jvmmessaging.Parser {
		return cannedJava{
			"main listener": {Package: "org.example.orders", Imports: []string{"org.example.events.*", "org.example.events.RefundIssued"},
				Listeners: []jvmmessaging.Listener{messagingListener("onRefund", "RefundIssued", "refunds", "refunds.retry"), messagingListener("onMystery", "Mystery")}},
			"test listener": {Package: "org.example.orders", Listeners: []jvmmessaging.Listener{messagingListener("onTest", "TestOnlyEvent", "t")}},
		}
	}
	t.Cleanup(func() { jvmParser = old })
	withTerminalStderr(t)
	root, ws = t.TempDir(), t.TempDir()
	summaryClone(t, root, "orders", map[string]string{"Cargo.toml": messagingPom, "Dockerfile": "FROM scratch\n",
		messagingMain: "main listener", messagingTest: "test listener"})
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n"+settings)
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

const messagingSettings = "extractors:\n  jvmmessaging:\n    listenerAnnotations: [OnMessage]\n"

func TestScanShowsConsumedMessageTypesAsUsedInterfacesAndLeavesTestSourceOut(t *testing.T) {
	m, _, _, _ := messagingScan(t, messagingSettings)
	var doc struct {
		Units []struct {
			Key            string
			UsedInterfaces []struct {
				Kind, Name, Provenance string
				Topics                 []string
			}
			UnresolvedUses []struct{ Name, Kind string }
		}
	}
	if err := json.Unmarshal([]byte(m), &doc); err != nil {
		t.Fatal(err)
	}
	for _, u := range doc.Units {
		if u.Key != "acme/orders" {
			continue
		}
		if len(u.UsedInterfaces) != 1 || u.UsedInterfaces[0].Kind != "message" || u.UsedInterfaces[0].Name != "org.example.events.RefundIssued" ||
			u.UsedInterfaces[0].Provenance != "Extracted" || strings.Join(u.UsedInterfaces[0].Topics, ",") != "refunds,refunds.retry" {
			t.Errorf("usedInterfaces = %+v, want RefundIssued on refunds and refunds.retry", u.UsedInterfaces)
		}
		if len(u.UnresolvedUses) != 1 || u.UnresolvedUses[0].Name != "Mystery" || u.UnresolvedUses[0].Kind != "message-type" {
			t.Errorf("unresolvedUses = %+v, want the Mystery payload", u.UnresolvedUses)
		}
		if strings.Contains(m, "TestOnlyEvent") {
			t.Error("a listener in test source reached the Map")
		}
		return
	}
	t.Fatalf("no acme/orders Unit in the Map:\n%s", m)
}

func TestScanSummaryCountsMessageTypesAndUnresolvedUsesPerRepository(t *testing.T) {
	_, errOut, _, _ := messagingScan(t, messagingSettings)
	var header, row string
	for _, line := range strings.Split(errOut, "\n") {
		switch {
		case strings.HasPrefix(line, "Repository"):
			header = line
		case strings.HasPrefix(line, "acme/orders"):
			row = line
		}
	}
	if !strings.Contains(header, "Message types") || !strings.Contains(header, "Unresolved uses") || len(strings.Fields(row)) < 5 ||
		!strings.Contains(row, "  1  ") && !strings.Contains(row, " 1 ") {
		t.Errorf("summary lacks the per-Repository counts:\n%s", errOut)
	}
	if f := strings.Fields(row); f[len(f)-2] != "1" || f[len(f)-3] != "1" {
		t.Errorf("row %q: want Message types 1 and Unresolved uses 1 before the warnings column", row)
	}
}

func TestScanGivesTheParserOnlyTheAnnotationsOfTheExtractorSettings(t *testing.T) {
	messagingScan(t, "extractors:\n  jvmmessaging:\n    listenerAnnotations: [OnMessage, com.acme.Subscribe]\n")
	want := []string{"OnMessage", "com.acme.Subscribe"}
	if len(parsedWith) == 0 {
		t.Fatal("the parser was never called")
	}
	for _, got := range parsedWith {
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Parse annotations = %q, want %q from workspace.yaml", got, want)
		}
	}
}

func TestScanSummaryShowsMessageColumnsOnlyWhenARepositoryHasACount(t *testing.T) {
	render := func(r scan.RepositorySummary) string {
		var b bytes.Buffer
		renderScanSummary(&b, scan.Summary{Repositories: []scan.RepositorySummary{r}})
		return b.String()
	}
	none := render(scan.RepositorySummary{Name: "acme/plain", Units: 1})
	if strings.Contains(none, "Message types") || strings.Contains(none, "Unresolved uses") {
		t.Errorf("a scan with no Message type or Unresolved use counts printed the columns:\n%s", none)
	}
	for name, r := range map[string]scan.RepositorySummary{
		"message types":   {Name: "acme/orders", Units: 1, MessageTypes: 2},
		"unresolved uses": {Name: "acme/orders", Units: 1, UnresolvedMessageUses: 1},
	} {
		got := render(r)
		if !strings.Contains(got, "Message types") || !strings.Contains(got, "Unresolved uses") {
			t.Errorf("a scan with a count of %s above zero lacks the columns:\n%s", name, got)
		}
	}
}

func TestScanOfAnUnchangedMessageFixtureProducesNoDiff(t *testing.T) {
	first, _, root, ws := messagingScan(t, messagingSettings)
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

func TestScanRecordsARepositoryOverItsTimeBudgetAsPartialWithAWarning(t *testing.T) {
	m, errOut, _, _ := messagingScan(t, messagingSettings+"    timeBudget: 1ns\n")
	var doc struct {
		Repositories []struct {
			Name    string
			Partial bool
		}
	}
	if err := json.Unmarshal([]byte(m), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Repositories) != 1 || !doc.Repositories[0].Partial {
		t.Errorf("repositories = %+v, want orders recorded partial", doc.Repositories)
	}
	if !strings.Contains(errOut, "time budget") {
		t.Errorf("summary lacks the budget warning:\n%s", errOut)
	}
}

func TestScanWithConfiguredListenersButNoParserBuildWarnsAndRecordsRepositoryPartial(t *testing.T) {
	old := jvmParser
	jvmParser = nil
	t.Cleanup(func() { jvmParser = old })
	t.Setenv("HOME", t.TempDir())
	withTerminalStderr(t)
	root, ws := t.TempDir(), t.TempDir()
	summaryClone(t, root, "orders", map[string]string{"Cargo.toml": messagingPom, "Dockerfile": "FROM scratch\n", messagingMain: "main listener"})
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n"+messagingSettings)
	var errb bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &errb); code != 0 {
		t.Fatalf("scan exit %d:\n%s", code, errb.String())
	}
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errb.String(), "no Java parser") || !strings.Contains(string(raw), `"partial": true`) {
		t.Errorf("want a no-parser warning and a partial Repository:\n%s\n%s", errb.String(), raw)
	}
}
