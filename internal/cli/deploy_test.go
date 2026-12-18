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
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/suite.git\n")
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

func TestDeploymentsRenderedOnUnitAndRepositoryPages(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	repo := filepath.Join(root, "suite")
	git(t, root, "init", "-q", "-b", "main", repo)
	write(t, filepath.Join(repo, "api/Cargo.toml"), "[package]\nname = \"api\"\n")
	write(t, filepath.Join(repo, "api/Dockerfile"), "FROM scratch\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/suite.git\n")
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	unit := readFile(t, ws, "units", "acme__suite__api.md")
	for _, want := range []string{"## Deployments", "Docker", "Dockerfile"} {
		if !strings.Contains(unit, want) {
			t.Errorf("unit page lacks %q:\n%s", want, unit)
		}
	}
	repoPage := readFile(t, ws, "repositories", "acme__suite.md")
	for _, want := range []string{"## Deployments", "Docker", "../units/acme__suite__api.md"} {
		if !strings.Contains(repoPage, want) {
			t.Errorf("repository page lacks %q:\n%s", want, repoPage)
		}
	}
}

func TestScanDescriptorDeploymentsShareDataStoreAndUndirectedTopicsCreateNoRelationship(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	dir := filepath.Join(root, "suite")
	git(t, root, "init", "-q", "-b", "main", dir)
	for _, unit := range []string{"api", "worker"} {
		write(t, filepath.Join(dir, unit, "Cargo.toml"), "[package]\nname = \""+unit+"\"\n")
	}
	// One Descriptor file states both Units' Deployments, so its shared names link them.
	write(t, filepath.Join(dir, ".atlas.yaml"), `
units:
  - path: api
    deployments:
      - tool: kubernetes
        topics: [orders.events]
        data_stores: [orders-db]
  - path: worker
    deployments:
      - tool: kubernetes
        topics: [orders.events]
        data_stores: [orders-db]
`)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/suite.git\n")
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key               string
			PublishesConsumes []struct {
				Name       string
				Provenance string
			}
			SharesDataStore []struct {
				Name string
				With []string
			}
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 2 {
		t.Fatal(err, string(raw))
	}
	for _, u := range m.Units {
		other := "acme/suite/worker"
		if u.Key == "acme/suite/worker" {
			other = "acme/suite/api"
		}
		if len(u.PublishesConsumes) != 0 || // a Deployment Topic carries no direction (ADR-0017)
			len(u.SharesDataStore) != 1 || u.SharesDataStore[0].Name != "orders-db" ||
			len(u.SharesDataStore[0].With) != 1 || u.SharesDataStore[0].With[0] != other {
			t.Fatalf("%+v", u)
		}
	}
}
