package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
)

// rustClone makes a committed clone at root/folder with origin remote, holding one Rust package.
func rustClone(t *testing.T, root, folder, remote, pkg string) {
	t.Helper()
	dir := initRepo(t, root, folder, remote)
	write(t, filepath.Join(dir, "Cargo.toml"), "[package]\nname = \""+pkg+"\"\nversion = \"0.1.0\"\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "init")
}

func mapJSON(t *testing.T, ws string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestScanMatchesCoreRepositoriesByOriginNotFolderName(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	rustClone(t, root, "orders-checkout", "https://github.com/acme/orders.git", "orders-api")
	rustClone(t, root, "billing", "git@github.com:someone/billing.git", "foreign-billing")
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git", "git@github.com:acme/billing.git"))

	code, errOut := atlas(root, ws)
	if code == 0 {
		t.Fatalf("scan exit 0, want a failure: acme/billing has no clone:\n%s", errOut)
	}
	if !strings.Contains(errOut, "acme/billing: no clone found") {
		t.Errorf("stderr does not name acme/billing as not cloned:\n%s", errOut)
	}

	ws = t.TempDir() // a fresh Workspace: the failed scan left a Run journal behind
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git"))
	if code, errOut := atlas(root, ws); code != 0 {
		t.Fatalf("scan exit %d:\n%s", code, errOut)
	}
	m := mapJSON(t, ws)
	if !strings.Contains(m, "orders-api") {
		t.Errorf("the core clone in folder orders-checkout is not mapped:\n%s", m)
	}
	if strings.Contains(m, "foreign-billing") {
		t.Errorf("the clone in folder billing with a foreign origin is mapped:\n%s", m)
	}
}

func TestScanSummaryNamesUnlistedAndExcludedClones(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	rustClone(t, root, "orders", "git@github.com:acme/orders.git", "orders-api")
	rustClone(t, root, "scratch", "git@github.com:acme/scratch.git", "scratch-pkg")
	rustClone(t, root, "lib", "https://gitlab.com/acme/vendored/lib.git", "vendored-lib")
	rustClone(t, root, "orders-sandbox", "git@github.com:acme/orders-sandbox.git", "sandbox-pkg")
	initRepo(t, root, "remoteless", "")
	write(t, filepath.Join(ws, "workspace.yaml"), cli.WorkspaceProfile{
		Core:                 []string{"git@github.com:acme/orders.git"},
		ExcludedOwners:       []string{"gitlab.com/acme/vendored"},
		ExcludedRepositories: []string{"github.com/acme/*-sandbox"},
	}.YAML())

	code, errOut := atlas(root, ws)
	if code != 0 {
		t.Fatalf("scan exit %d:\n%s", code, errOut)
	}
	m := mapJSON(t, ws)
	for _, stray := range []string{"scratch-pkg", "vendored-lib", "sandbox-pkg"} {
		if strings.Contains(m, stray) {
			t.Errorf("stray clone package %s is in the Map", stray)
		}
	}
	for _, want := range []string{
		"folder=scratch status=unlisted",
		"folder=remoteless status=unlisted",
		"folder=lib status=excluded exclusion=\"excluded Git owner gitlab.com/acme/vendored",
		"folder=orders-sandbox status=excluded exclusion=\"excluded name glob \\\"github.com/acme/*-sandbox\\\"",
	} {
		if !strings.Contains(errOut, want) {
			t.Errorf("summary lacks %q:\n%s", want, errOut)
		}
	}
	if strings.Contains(errOut, "folder=orders ") {
		t.Errorf("the core clone is named as a stray:\n%s", errOut)
	}
}

func TestAFailedScanStillNamesStrayClones(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	rustClone(t, root, "orders", "git@github.com:acme/orderz.git", "orders-api")
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git"))
	code, errOut := atlas(root, ws)
	if code == 0 || !strings.Contains(errOut, "folder=orders status=unlisted") {
		t.Fatalf("scan exit %d, want a failure that names the typo'd clone as unlisted:\n%s", code, errOut)
	}
}
