package cli

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanSummaryCountsPublishesConsumesByJoinKey(t *testing.T) {
	withTerminalStderr(t)
	root, ws := t.TempDir(), t.TempDir()
	for _, name := range []string{"orders", "payments"} {
		summaryClone(t, root, name, map[string]string{"Cargo.toml": "[package]\nname = \"" + name + "\"\n"})
	}
	summaryClone(t, root, "platform-deploy", map[string]string{
		"acls/orders.yaml":   "writes: [orders.created]\nreads: [payments.settled]\n",
		"acls/payments.yaml": "writes: [payments.settled]\nreads: [orders.created]\n",
	})
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\n  - git@github.com:acme/payments.git\n  - git@github.com:acme/platform-deploy.git\n"+
		"conventions:\n  - name: acls\n    kind: topic-acl\n    file: \"acls/{unit}.yaml\"\n    fields: {read: reads, write: writes}\n")
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	if want := "Publishes / Consumes: 4 joined on topic.\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("summary lacks %q:\n%s", want, stderr.String())
	}
}

func TestScanSummaryOmitsThePublishesConsumesLineWithoutDirectedRelationships(t *testing.T) {
	withTerminalStderr(t)
	root, ws := summaryFixture(t)
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	if strings.Contains(stderr.String(), "Publishes / Consumes") {
		t.Errorf("no Relationship was found, yet the summary names Publishes / Consumes:\n%s", stderr.String())
	}
}
