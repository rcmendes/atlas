package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apoema/atlas/internal/config"
)

func load(t *testing.T, yaml string) (config.Workspace, error) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "workspace.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	return config.Load(dir)
}

func TestKnowledgeMustBeAListedRepository(t *testing.T) {
	w, err := load(t, "repositories:\n  - git@github.com:acme/orders.git\n  - git@github.com:acme/hub.git\nknowledge:\n  - git@github.com:acme/hub.git\n")
	if err != nil || len(w.Knowledge) != 1 || w.Knowledge[0] != "acme/hub" {
		t.Fatal(w.Knowledge, err)
	}
	_, err = load(t, "repositories:\n  - git@github.com:acme/orders.git\nknowledge:\n  - git@github.com:acme/hub.git\n")
	if err == nil || !strings.Contains(err.Error(), "knowledge[0]") || !strings.Contains(err.Error(), "not listed under repositories") {
		t.Fatal(err)
	}
}

func TestRepositoriesSharingAFolderNameAreRejected(t *testing.T) {
	_, err := load(t, "repositories:\n  - git@github.com:a/x.git\n  - git@github.com:b/x.git\n")
	if err == nil || !strings.Contains(err.Error(), "a/x") || !strings.Contains(err.Error(), "b/x") || !strings.Contains(err.Error(), "same folder") {
		t.Fatal(err)
	}
}

func TestExcludePathsAreValidated(t *testing.T) {
	w, err := load(t, "repositories:\n  - git@github.com:acme/orders.git\nexclude:\n  - spikes\n  - docs/legacy/\n  - labs/*\n")
	if err != nil || len(w.Exclude) != 3 || w.Exclude[0] != "spikes" || w.Exclude[1] != "docs/legacy" || w.Exclude[2] != "labs/*" {
		t.Fatal(w.Exclude, err)
	}
	for _, bad := range []string{"/abs", "a/../b", "", "  "} {
		_, err = load(t, "repositories:\n  - git@github.com:acme/orders.git\nexclude:\n  - \""+bad+"\"\n")
		if bad != "" && bad != "  " {
			// "" and whitespace normalize to empty and are rejected too
		}
		if err == nil {
			t.Fatalf("%q should fail", bad)
		}
	}
}
