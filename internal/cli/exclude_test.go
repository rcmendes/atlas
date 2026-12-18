package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func scanRepo(t *testing.T, files map[string]string, workspaceYAML string) []map[string]any {
	t.Helper()
	root, ws := t.TempDir(), t.TempDir()
	repo := filepath.Join(root, "hub")
	git(t, root, "init", "-q", "-b", "main", repo)
	for p, c := range files {
		write(t, filepath.Join(repo, p), c)
	}
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), workspaceYAML)
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []map[string]any `json:"units"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err, string(raw))
	}
	return m.Units
}

func TestScanSkipsSpikeExampleAndFixtureFolders(t *testing.T) {
	units := scanRepo(t, map[string]string{
		"package.json":                 `{"name":"hub"}`,
		"spikes/exp/package.json":      `{"name":"exp"}`,
		"docs/examples/package.json":   `{"name":"ex"}`,
		"libs/x/fixtures/package.json": `{"name":"fx"}`,
		"scratch/package.json":         `{"name":"scratch"}`,
		"scratch/tools/package.json":   `{"name":"tool"}`,
	}, "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/hub.git\nexclude:\n  - scratch\n")
	if len(units) != 1 || units[0]["key"] != "acme/hub" {
		t.Fatalf("%v", units)
	}
}

func TestScanTauriWrapperPackageIsOneApp(t *testing.T) {
	units := scanRepo(t, map[string]string{
		"web/package.json":                  `{"name":"web"}`,
		"desktop/package.json":              `{"name":"@acme/desktop"}`,
		"desktop/src-tauri/tauri.conf.json": `{"build":{"frontendDist":"../../web/dist"}}`,
	}, "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/hub.git\n")
	if len(units) != 2 {
		t.Fatalf("%v", units)
	}
	var app map[string]any
	for _, u := range units {
		if u["key"] == "acme/hub/desktop" {
			app = u
		}
	}
	if app == nil || app["kind"] != "App" {
		t.Fatalf("%v", units)
	}
}
