package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanDockerServiceAndTauriBundles(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	repo := filepath.Join(root, "suite")
	git(t, root, "init", "-q", "-b", "main", repo)
	for p, c := range map[string]string{
		"api/Cargo.toml":                    "[package]\nname = \"api\"\n",
		"api/Dockerfile":                    "FROM scratch\n",
		"web/package.json":                  `{"name":"web"}`,
		"desktop/Cargo.toml":                "[package]\nname = \"desktop\"\n",
		"desktop/src-tauri/tauri.conf.json": `{"build":{"frontendDist":"../../web/dist"}}`,
	} {
		write(t, filepath.Join(repo, p), c)
	}
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/suite.git\n")
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key         string
			Kind        string
			Conflicts   []map[string]any
			Deployments []map[string]any
			Bundles     []struct{ To string }
			AffectedBy  []string
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 3 {
		t.Fatal(err, string(raw))
	}
	api, desktop, web := m.Units[0], m.Units[1], m.Units[2]
	// The Dockerfile settles the kind, but cargo-vs-dockerfile stays flagged as a kind Conflict.
	if api.Kind != "Service" || len(api.Conflicts) != 1 || api.Conflicts[0]["field"] != "kind" ||
		len(api.Deployments) != 1 ||
		api.Deployments[0]["tool"] != "Docker" || api.Deployments[0]["unit"] != "acme/suite/api" {
		t.Fatalf("%+v", api)
	}
	if desktop.Kind != "App" || len(desktop.Conflicts) != 1 || desktop.Conflicts[0]["field"] != "kind" ||
		len(desktop.Bundles) != 1 || desktop.Bundles[0].To != "acme/suite/web" ||
		len(desktop.AffectedBy) != 1 || desktop.AffectedBy[0] != "acme/suite/web" || len(web.AffectedBy) != 0 {
		t.Fatalf("%+v %+v", desktop, web)
	}
}

func TestScanSharedTopicAndDataStoreRelationships(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	for _, repo := range []string{"orders", "notify"} {
		dir := filepath.Join(root, repo)
		git(t, root, "init", "-q", "-b", "main", dir)
		write(t, filepath.Join(dir, "api/Cargo.toml"), "[package]\nname = \""+repo+"\"\n")
		write(t, filepath.Join(dir, ".atlas.yaml"), `
units:
  - path: api
    deployments:
      - tool: kubernetes
        topics: [orders.events]
        data_stores: [orders-db]
`)
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-q", "-m", "init")
	}
	write(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\n  - git@github.com:acme/notify.git\n")
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key               string
			PublishesConsumes []struct {
				To    string
				Topic string
			}
			SharedDataStores []struct {
				To    string
				Store string
			}
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 2 {
		t.Fatal(err, string(raw))
	}
	for _, u := range m.Units {
		other := "acme/notify/api"
		if u.Key == "acme/notify/api" {
			other = "acme/orders/api"
		}
		if len(u.PublishesConsumes) != 1 || u.PublishesConsumes[0].To != other ||
			u.PublishesConsumes[0].Topic != "orders.events" ||
			len(u.SharedDataStores) != 1 || u.SharedDataStores[0].To != other ||
			u.SharedDataStores[0].Store != "orders-db" {
			t.Fatalf("%+v", u)
		}
	}
	page := readFile(t, ws, "units/acme__orders__api.md")
	for _, want := range []string{"## Publishes / consumes", "`acme/notify/api` topic `orders.events`", "## Shares data stores", "`acme/notify/api` store `orders-db`"} {
		if !strings.Contains(page, want) {
			t.Fatalf("unit page missing %q:\n%s", want, page)
		}
	}
}
