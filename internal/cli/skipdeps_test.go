package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// scanRepos scans git repos (name -> files) and returns the parsed map.json units.
func scanRepos(t *testing.T, repos map[string]map[string]string, workspaceYAML string) []map[string]any {
	t.Helper()
	root, ws := t.TempDir(), t.TempDir()
	for name, files := range repos {
		repo := filepath.Join(root, name)
		git(t, root, "init", "-q", "-b", "main", repo)
		for f, c := range files {
			write(t, filepath.Join(repo, f), c)
		}
		git(t, repo, "add", ".")
		git(t, repo, "commit", "-q", "-m", "init")
	}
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

func unitByKey(units []map[string]any, key string) map[string]any {
	for _, u := range units {
		if u["key"] == key {
			return u
		}
	}
	return nil
}

func TestScanIgnoresOpenAPIAndConventionMatchesInDependencyFolders(t *testing.T) {
	spec := "openapi: 3.0.0\ninfo:\n  title: Third Party\npaths:\n  /x:\n    get: {}\n"
	units := scanRepos(t, map[string]map[string]string{
		"billing": {
			"Cargo.toml":                  "[package]\nname = \"billing\"\nversion = \"0.1.0\"\n",
			"vendor/dep/openapi.yaml":     spec,
			"node_modules/x/openapi.yaml": spec,
			"target/doc/openapi.yaml":     spec,
		},
		"web": {
			"Cargo.toml":                       "[package]\nname = \"web\"\nversion = \"0.1.0\"\n",
			"vendor/p/contract.pin.json":       `{"provider":"acme/billing","tag":"v1","asset":"openapi.yaml"}`,
			"node_modules/p/contract.pin.json": `{"provider":"acme/billing","tag":"v1","asset":"openapi.yaml"}`,
		},
	}, "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/billing.git\n      - url: git@github.com:acme/web.git\n"+
		"conventions:\n  - name: pinned-contract\n    file: contract.pin.json\n    fields: {provider: provider, tag: tag, asset: asset}\n")
	billing, web := unitByKey(units, "acme/billing"), unitByKey(units, "acme/web")
	if billing == nil || web == nil {
		t.Fatalf("%v", units)
	}
	ifaces, _ := billing["interfaces"].([]any)
	for _, i := range ifaces {
		if i.(map[string]any)["kind"] == "http" {
			t.Fatalf("vendored OpenAPI produced an interface: %v", i)
		}
	}
	if got, _ := web["pinnedContracts"].([]any); len(got) != 0 {
		t.Fatalf("vendored convention match produced facts: %v", got)
	}
}

func TestScanReadsDescriptorEvenWhenExcluded(t *testing.T) {
	units := scanRepos(t, map[string]map[string]string{
		"hub": {
			"Cargo.toml":  "[package]\nname = \"hub\"\nversion = \"0.1.0\"\n",
			".atlas.yaml": "units:\n  - {path: \"\", kind: App}\n",
		},
	}, "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/hub.git\nexclude:\n  - .atlas.yaml\n")
	if u := unitByKey(units, "acme/hub"); u == nil || u["kind"] != "App" {
		t.Fatalf("%v", units)
	}
}

func scanMapFiles(t *testing.T, files map[string]string, workspaceYAML string) (ws string, repos []map[string]any) {
	t.Helper()
	root, ws := t.TempDir(), t.TempDir()
	repo := filepath.Join(root, "hub")
	git(t, root, "init", "-q", "-b", "main", repo)
	for f, c := range files {
		write(t, filepath.Join(repo, f), c)
	}
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), workspaceYAML)
	for i := 0; i < 2; i++ {
		before, _ := os.ReadFile(filepath.Join(ws, "map.json"))
		if code, err := atlas(root, ws); code != 0 {
			t.Fatal(code, err)
		}
		after, _ := os.ReadFile(filepath.Join(ws, "map.json"))
		if i == 1 && string(before) != string(after) {
			t.Fatal("two scans of an unchanged Repository wrote different map.json")
		}
		if i == 1 {
			var m struct {
				Repositories []map[string]any `json:"repositories"`
			}
			if err := json.Unmarshal(after, &m); err != nil {
				t.Fatal(err)
			}
			repos = m.Repositories
		}
	}
	return ws, repos
}

func TestScanRecordsSkippedPathGroupsNotFiles(t *testing.T) {
	ws, repos := scanMapFiles(t, map[string]string{
		"package.json":            `{"name":"hub"}`,
		"vendor/a/x.go":           "x",
		"vendor/b/y.go":           "y",
		"web/node_modules/p/i.js": "x",
		"spikes/e/p.json":         "x",
		"docs/examples/p.json":    "x",
		"libs/x/fixtures/f.json":  "x",
		"legacy/a/b.go":           "x",
		"legacy/c.go":             "x",
	}, "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/hub.git\nexclude:\n  - legacy\n")
	got, _ := repos[0]["skipped"].([]any)
	var lines []string
	for _, g := range got {
		m := g.(map[string]any)
		lines = append(lines, m["path"].(string)+" ("+m["rule"].(string)+")")
	}
	want := []string{"docs/examples (examples)", "legacy (exclude)", "libs/x/fixtures (fixtures)", "spikes (spikes)", "vendor (dependency folder)", "web/node_modules (dependency folder)"}
	if len(lines) != len(want) {
		t.Fatalf("%v want %v", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("%v want %v", lines, want)
		}
	}
	page, _ := os.ReadFile(filepath.Join(ws, "repositories", "acme__hub.md"))
	if !strings.Contains(string(page), "## Skipped path groups") {
		t.Fatalf("repository page lacks the groups:\n%s", page)
	}
}

func TestScanRecordsRootDocHashesNotContent(t *testing.T) {
	_, repos := scanMapFiles(t, map[string]string{
		"package.json": `{"name":"hub"}`,
		"README.md":    "hello\n",
		"AGENTS.md":    "SECRET-PROSE\n",
	}, "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/hub.git\n")
	h, _ := repos[0]["docHashes"].(map[string]any)
	// git hash-object of "hello\n".
	if h["README.md"] != "ce013625030ba8dba906f756967f9e9ca394464a" || len(h) != 2 {
		t.Fatalf("%v", repos[0])
	}
	raw, _ := json.Marshal(repos)
	if strings.Contains(string(raw), "SECRET-PROSE") {
		t.Fatal("Root docs content leaked into the Map")
	}
}

func TestScanWithoutRootDocsRecordsNoHashes(t *testing.T) {
	_, repos := scanMapFiles(t, map[string]string{"package.json": `{"name":"hub"}`}, "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/hub.git\n")
	if _, ok := repos[0]["docHashes"]; ok {
		t.Fatalf("%v", repos[0])
	}
}
