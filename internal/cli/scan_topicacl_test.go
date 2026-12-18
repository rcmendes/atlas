package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const aclWorkspace = `profiles:
  - name: default
    core:
      - url: git@github.com:acme/orders.git
      - url: git@github.com:acme/payments.git
      - url: git@github.com:acme/platform-deploy.git
conventions:
  - name: topic-acls
    kind: topic-acl
    file: "acls/{unit}.yaml"
    fields: {read: reads, write: writes}
`

// aclFixture builds two service Repositories and a deploy Repository holding their per-service ACL files:
// the ACL files sit in a Repository that holds neither Unit. files overrides the deploy Repository's files.
func aclFixture(t *testing.T, deployFiles map[string]string) (root, ws string) {
	t.Helper()
	root, ws = t.TempDir(), t.TempDir()
	for _, name := range []string{"orders", "payments"} {
		repo := filepath.Join(root, name)
		git(t, root, "init", "-q", "-b", "main", repo)
		write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \""+name+"\"\n")
		write(t, filepath.Join(repo, "Dockerfile"), "FROM scratch\n")
		git(t, repo, "add", ".")
		git(t, repo, "commit", "-q", "-m", "init")
	}
	deploy := filepath.Join(root, "platform-deploy")
	git(t, root, "init", "-q", "-b", "main", deploy)
	for f, c := range deployFiles {
		write(t, filepath.Join(deploy, f), c)
	}
	git(t, deploy, "add", ".")
	git(t, deploy, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), aclWorkspace)
	return root, ws
}

type topicEntry struct {
	Name, Provenance, Direction, JoinKey string
	Source                               *struct{ Repository, Location string }
}

func topicsByUnit(t *testing.T, ws string) map[string][]topicEntry {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Units []struct {
			Key               string
			PublishesConsumes []topicEntry
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	out := map[string][]topicEntry{}
	for _, u := range m.Units {
		out[u.Key] = u.PublishesConsumes
	}
	return out
}

func mapFiles(t *testing.T, ws string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.Walk(ws, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		rel, rerr := filepath.Rel(ws, p)
		if rerr != nil {
			return rerr
		}
		out[rel] = string(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestScanTopicACLFilesYieldDirectedInferredRelationshipsJoinedOnTheTopic(t *testing.T) {
	root, ws := aclFixture(t, map[string]string{
		"acls/orders.yaml":   "writes: [orders.created]\nreads: [payments.settled]\npassword: do-not-record\n",
		"acls/payments.yaml": "writes: [payments.settled]\nreads: [orders.created]\nbootstrap: \"broker.internal:9092\"\n",
	})
	if code, errOut := atlas(root, ws); code != 0 {
		t.Fatal(code, errOut)
	}
	got := topicsByUnit(t, ws)
	for unit, want := range map[string][]string{
		"acme/orders":   {"orders.created publishes", "payments.settled consumes"},
		"acme/payments": {"orders.created consumes", "payments.settled publishes"},
	} {
		var lines []string
		for _, e := range got[unit] {
			if e.Provenance != "Inferred" || e.JoinKey != "topic" || e.Source == nil || e.Source.Repository != "acme/platform-deploy" {
				t.Errorf("%s entry %+v: want Inferred, joined on the topic, sourced from the deploy Repository", unit, e)
			}
			lines = append(lines, e.Name+" "+e.Direction)
		}
		if !reflect.DeepEqual(lines, want) {
			t.Errorf("%s PublishesConsumes = %v, want %v", unit, lines, want)
		}
	}
	first := mapFiles(t, ws)
	for name, content := range first {
		if strings.Contains(content, "do-not-record") || strings.Contains(content, "broker.internal") {
			t.Errorf("%s records a non-Topic value from an ACL file", name)
		}
	}
	page := first[filepath.Join("units", "acme__orders.md")]
	for _, want := range []string{"## Publishes / Consumes", "Topic `orders.created` (Inferred) publishes, joined on topic", "Topic `payments.settled` (Inferred) consumes, joined on topic"} {
		if !strings.Contains(page, want) {
			t.Errorf("Unit page lacks %q:\n%s", want, page)
		}
	}
	// re-scanning an unchanged fixture produces no diff in any file of the Map
	if code, errOut := atlas(root, ws); code != 0 {
		t.Fatal(code, errOut)
	}
	if second := mapFiles(t, ws); !reflect.DeepEqual(first, second) {
		for name := range first {
			if first[name] != second[name] {
				t.Errorf("re-scan changed %s", name)
			}
		}
	}
}

func TestScanWithUntypedMessagesAndNoACLYieldsNoRelationship(t *testing.T) {
	root, ws := aclFixture(t, map[string]string{
		"README.md":          "acls live elsewhere\n",
		"topics/orders.yaml": "writes: [orders.created]\n", // not where the rule looks
		"acls/orders.json":   `{"writes":["orders.created"]}`,
	})
	orders := filepath.Join(root, "orders")
	write(t, filepath.Join(orders, "src/main.rs"), "fn main() { producer.send(\"orders.created\", payload); }\n")
	write(t, filepath.Join(orders, "docker-compose.yml"), "services:\n  api:\n    build: .\n    depends_on: [bus]\n  bus: {image: \"redpandadata/redpanda\"}\n")
	git(t, orders, "add", ".")
	git(t, orders, "commit", "-q", "-m", "untyped messages")
	if code, errOut := atlas(root, ws); code != 0 {
		t.Fatal(code, errOut)
	}
	got := topicsByUnit(t, ws)
	if len(got) != 2 {
		t.Fatalf("want the 2 service Units, got %v", got)
	}
	for unit, entries := range got {
		if len(entries) != 0 {
			t.Errorf("%s has Publishes / Consumes %+v, want none", unit, entries)
		}
	}
}

// A Map written before direction existed holds only a name and provenance per Topic; a re-scan upgrades it. The old
// Map carries a Unit profile the scan cannot rebuild, so the profile surviving the re-scan proves the old Map was read.
func TestRescanUpgradesAMapInTheOldPublishesConsumesShape(t *testing.T) {
	root, ws := aclFixture(t, map[string]string{"acls/orders.yaml": "writes: [orders.created]\n"})
	old := `{"repositories":[],"units":[{"key":"acme/orders","displayName":"orders","kind":"Service","repository":"acme/orders","path":"",
"profile":{"purpose":"carried from the old Map","capabilities":[],"concepts":[],"owningTeam":"","stack":[],"components":{},"provenance":"Inferred"},
"publishesConsumes":[{"name":"orders.created","provenance":"Inferred"}]}],"requirementHistory":null,"externalSystems":[]}`
	write(t, filepath.Join(ws, "map.json"), old)
	if code, errOut := atlas(root, ws); code != 0 {
		t.Fatal(code, errOut)
	}
	got := topicsByUnit(t, ws)["acme/orders"]
	if len(got) != 1 || got[0].Name != "orders.created" || got[0].Direction != "publishes" || got[0].JoinKey != "topic" {
		t.Fatalf("re-scan left %+v, want the entry directed and joined on the Topic", got)
	}
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "carried from the old Map") {
		t.Errorf("the old Map's profile was not carried, so the old Map was not read:\n%s", raw)
	}
}
