package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/runjournal"
)

// ownJournals gives the test a machine of its own, so journals left by other tests are not seen.
func ownJournals(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
}

// journals lists the Run journals the machine holds for scans.
func journals(t *testing.T) []string {
	t.Helper()
	runs, err := runjournal.Root()
	if err != nil {
		t.Fatal(err)
	}
	found, err := filepath.Glob(filepath.Join(runs, "*", "scan.json"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestCleanScanLeavesNoRunJournal(t *testing.T) {
	ownJournals(t)
	root, ws, _ := fixture(t)
	if code, out, errOut := scanCLI(root, ws); code != 0 {
		t.Fatalf("exit %d: %s%s", code, out, errOut)
	}
	if got := journals(t); len(got) != 0 {
		t.Errorf("Run journals after a clean scan = %v, want none", got)
	}
}

func TestScanWithAMissingCloneLeavesTheMapAndKeepsAPrivateJournalOutsideIt(t *testing.T) {
	ownJournals(t)
	root, ws, _ := fixture(t)
	if code, out, errOut := scanCLI(root, ws); code != 0 {
		t.Fatalf("first scan: exit %d: %s%s", code, out, errOut)
	}
	before, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n      - url: https://github.com/acme/ghost.git\n")
	code, _, errOut := scanCLI(root, ws)
	if code == 0 || !strings.Contains(errOut, "acme/ghost: no clone found") {
		t.Fatalf("exit %d, want non-zero naming acme/ghost and its reason:\n%s", code, errOut)
	}
	after, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatalf("os.ReadFile(map.json) after the scan: %v", err)
	}
	if string(after) != string(before) {
		t.Error("map.json changed although a Repository failed")
	}
	found := journals(t)
	if len(found) != 1 {
		t.Fatalf("Run journals after a failed scan = %v, want 1", found)
	}
	for _, dir := range []string{ws, root} {
		if rel, err := filepath.Rel(dir, found[0]); err == nil && !strings.HasPrefix(rel, "..") {
			t.Errorf("journal %s lives inside %s", found[0], dir)
		}
	}
	fi, err := os.Stat(found[0])
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("journal mode = %v, want owner only", fi.Mode().Perm())
	}
	j, err := runjournal.Read(found[0])
	if err != nil || len(j.Items) != 2 || j.Items[0].Status != runjournal.Done || j.Items[1].Status != runjournal.Failed {
		t.Errorf("journal = %+v, %v, want acme/orders done and acme/ghost failed", j, err)
	}
}
