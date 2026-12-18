package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A broker image dependency or a broker env var name is a Deployment fact only: no Publishes / Consumes entry in the
// Map or in the generated Unit file. scanMapFiles scans twice and fails if the second scan changes map.json.
func TestBrokerLevelHintsAreDeploymentFactsOnlyInTheMap(t *testing.T) {
	ws, _ := scanMapFiles(t, map[string]string{
		"package.json": `{"name":"hub"}`,
		"Dockerfile":   "FROM scratch\n",
		"docker-compose.yml": `
services:
  api:
    build: .
    depends_on: [bus]
  bus: {image: "redpandadata/redpanda"}
`,
		"config/app.yml": "queue: ${KAFKA_BOOTSTRAP_HOST}\n",
	}, "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/hub.git\n")
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Units []struct {
			Key               string
			PublishesConsumes []json.RawMessage
			Deployments       []struct {
				Tool   string
				Topics []string
			}
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) == 0 {
		t.Fatal(err, string(raw))
	}
	topics := map[string]bool{}
	for _, u := range m.Units {
		if len(u.PublishesConsumes) != 0 {
			t.Errorf("%s publishes/consumes %s", u.Key, u.PublishesConsumes)
		}
		for _, d := range u.Deployments {
			for _, n := range d.Topics {
				topics[n] = true
			}
		}
	}
	if !topics["bus"] || !topics["KAFKA_BOOTSTRAP_HOST"] {
		t.Fatalf("deployment topics %v in %s", topics, raw)
	}
	entries, err := filepath.Glob(filepath.Join(ws, "units", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatalf("no Unit files under %s/units", ws)
	}
	for _, f := range entries {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "Publishes / Consumes") {
			t.Errorf("%s shows Publishes / Consumes:\n%s", f, b)
		}
	}
}
