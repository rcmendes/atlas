package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	}, "repositories:\n  - git@github.com:acme/billing.git\n  - git@github.com:acme/web.git\n"+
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
	}, "repositories:\n  - git@github.com:acme/hub.git\nexclude:\n  - .atlas.yaml\n")
	if u := unitByKey(units, "acme/hub"); u == nil || u["kind"] != "App" {
		t.Fatalf("%v", units)
	}
}
