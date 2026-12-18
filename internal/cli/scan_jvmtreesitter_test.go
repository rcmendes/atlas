package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The scans below run the real Java parser build (no canned parser) over the neutral Java fixtures of the JVM parser
// spike, copied under internal/adapters/jvmmessaging/treesitter/testdata.

const (
	realSettings   = "extractors:\n  jvmmessaging:\n    listenerAnnotations: [Listen]\n    publisherTypes: [Publisher]\n"
	realFixtureDir = "../adapters/jvmmessaging/treesitter/testdata"
)

func javaFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(realFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// realJavaScan scans an orders Repository that publishes (BaseHandler declares the publisher, OrderService inherits it)
// and a billing Repository that listens, with extra appended to the jvmmessaging settings.
func realJavaScan(t *testing.T, extra string) (mapJSON, stderr string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	withTerminalStderr(t)
	root, ws := t.TempDir(), t.TempDir()
	const dir = "src/main/java/example/orders/"
	summaryClone(t, root, "orders", map[string]string{"Cargo.toml": "[package]\nname = \"orders\"\n", "Dockerfile": "FROM scratch\n",
		dir + "BaseHandler.java": javaFixture(t, "BaseHandler.java"), dir + "OrderService.java": javaFixture(t, "OrderService.java")})
	summaryClone(t, root, "billing", map[string]string{"Cargo.toml": "[package]\nname = \"billing\"\n", "Dockerfile": "FROM scratch\n",
		dir + "OrderListener.java": javaFixture(t, "OrderListener.java"), "src/test/java/example/orders/OrderListenerTest.java": javaFixture(t, "OrderListenerTest.java")})
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n      - url: git@github.com:acme/billing.git\n"+realSettings+extra)
	var errb bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &errb); code != 0 {
		t.Fatalf("scan exit %d:\n%s", code, errb.String())
	}
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw), errb.String()
}

func TestScanOfJavaSourceJoinsPublisherAndListenerOnTheMessageType(t *testing.T) {
	m, errOut := realJavaScan(t, "")
	units := publishUnits(t, m)
	lines := func(key string) []string {
		var out []string
		for _, r := range units[key].PublishesConsumes {
			out = append(out, r.Name+" "+r.Direction+" "+r.JoinKey)
		}
		return out
	}
	if got, want := lines("acme/orders"), []string{"example.events.OrderPlaced publishes message-type"}; !reflect.DeepEqual(got, want) {
		t.Errorf("orders publishesConsumes = %q, want %q", got, want)
	}
	if got, want := lines("acme/billing"), []string{"example.events.OrderPlaced consumes message-type"}; !reflect.DeepEqual(got, want) {
		t.Errorf("billing publishesConsumes = %q, want %q (billing's listener topics are orders and orders-retry; the type joins it to orders)", got, want)
	}
	if strings.Contains(m, "OrderListenerTest") || strings.Contains(m, `"test"`) {
		t.Error("a listener in test source reached the Map")
	}
	if want := "joined on message-type"; !strings.Contains(errOut, want) {
		t.Errorf("summary lacks %q:\n%s", want, errOut)
	}
	// Only a joined type forms a relationship; OrderCancelled has no consumer here, so it is a used interface only.
	var used []string
	for _, u := range units["acme/orders"].UsedInterfaces {
		used = append(used, u.Name+" "+u.Direction)
	}
	if want := []string{"example.events.OrderCancelled publishes", "example.events.OrderPlaced publishes"}; !reflect.DeepEqual(used, want) {
		t.Errorf("orders usedInterfaces = %q, want %q", used, want)
	}
	if o := units["acme/orders"]; len(o.UnresolvedUses) == 0 {
		t.Errorf("orders unresolvedUses is empty, want the publish of build() whose type the parser cannot tell")
	}
}

func TestScanOfJavaSourceSkipsAFileOverTheByteCap(t *testing.T) {
	// OrderListener.java is 1101 bytes, OrderService.java 479.
	m, errOut := realJavaScan(t, "    maxFileBytes: 1000\n")
	if !strings.Contains(errOut, "OrderListener.java: over the 1000 byte cap, skipped") {
		t.Errorf("summary lacks the byte cap warning:\n%s", errOut)
	}
	units := publishUnits(t, m)
	if n := len(units["acme/billing"].PublishesConsumes) + len(units["acme/billing"].UsedInterfaces); n != 0 {
		t.Errorf("billing has %d relationships or uses, want none: the only Java file was over the cap", n)
	}
	if len(units["acme/orders"].UsedInterfaces) == 0 {
		t.Error("orders' files under the cap were not read")
	}
}

func TestScanOfJavaSourceStopsAtTheTimeBudget(t *testing.T) {
	m, errOut := realJavaScan(t, "    timeBudget: 1ns\n")
	if !strings.Contains(errOut, "time budget") || !strings.Contains(m, `"partial": true`) {
		t.Errorf("want a time budget warning and partial Repositories:\n%s\n%s", errOut, m)
	}
	if strings.Contains(m, "example.events.OrderPlaced") {
		t.Error("Java files were read after the budget was spent")
	}
}
