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
		summaryClone(t, root, name, map[string]string{"Cargo.toml": "[package]\nname = \"" + name + "\"\n", "Dockerfile": "FROM scratch\n"})
	}
	summaryClone(t, root, "platform-deploy", map[string]string{
		"acls/orders.yaml":   "writes: [orders.created]\nreads: [payments.settled]\n",
		"acls/payments.yaml": "writes: [payments.settled]\nreads: [orders.created]\n",
	})
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n      - url: git@github.com:acme/payments.git\n      - url: git@github.com:acme/platform-deploy.git\n"+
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

// An ACL file that names no Unit, or a name that matches several Services, is reported in the Warnings of the
// Repository holding the file, by Unit name only: no Topic, credential or file content.
func TestScanSummaryWarnsOfACLFilesThatNameNoUnitOrSeveral(t *testing.T) {
	withTerminalStderr(t)
	root, ws := t.TempDir(), t.TempDir()
	summaryClone(t, root, "orders", map[string]string{"Cargo.toml": "[package]\nname = \"orders\"\n", "Dockerfile": "FROM scratch\n"})
	summaryClone(t, root, "twin-a", map[string]string{"api/Cargo.toml": "[package]\nname = \"api\"\n", "api/Dockerfile": "FROM scratch\n"})
	summaryClone(t, root, "twin-b", map[string]string{"api/Cargo.toml": "[package]\nname = \"api\"\n", "api/Dockerfile": "FROM scratch\n"})
	summaryClone(t, root, "platform-deploy", map[string]string{
		"acls/orders.yaml": "writes: [orders.created]\n",
		"acls/ghost.yaml":  "writes: [ghost.topic]\npassword: do-not-record\n",
		"acls/api.yaml":    "writes: [api.topic]\n",
	})
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n      - url: git@github.com:acme/twin-a.git\n      - url: git@github.com:acme/twin-b.git\n      - url: git@github.com:acme/platform-deploy.git\n"+
		"conventions:\n  - name: acls\n    kind: topic-acl\n    file: \"acls/{unit}.yaml\"\n    fields: {read: reads, write: writes}\n")
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	var row string
	for _, line := range strings.Split(stderr.String(), "\n") {
		if strings.HasPrefix(line, "acme/platform-deploy") {
			row = line
		}
	}
	for _, want := range []string{`topic ACL names no Service: ghost`, `topic ACL names several Services, none linked: api`} {
		if !strings.Contains(row, want) {
			t.Errorf("platform-deploy row lacks %q:\n%s", want, stderr.String())
		}
	}
	for _, leak := range []string{"do-not-record", "ghost.topic", "api.topic"} {
		if strings.Contains(row, leak) {
			t.Errorf("the warning repeats %q from the ACL file: %s", leak, row)
		}
	}
}
