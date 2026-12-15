package runjournal_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/runjournal"
)

func TestSavedJournalIsOwnerOnlyAndReplacedAtomically(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs", "abc", "scan.json")
	j := runjournal.New(path, "scan", "/maps/acme", []string{"acme/a"})
	if err := j.Save(); err != nil {
		t.Fatal(err)
	}
	j.Items[0].Status = runjournal.Done
	if err := j.Save(); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("journal mode = %v, want no group or world access", fi.Mode().Perm())
	}
	di, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if di.Mode().Perm()&0o077 != 0 {
		t.Errorf("journal folder mode = %v, want no group or world access", di.Mode().Perm())
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("os.ReadDir(journal folder): %v", err)
	}
	if len(entries) != 1 {
		t.Errorf("journal folder holds %d files, want only the journal (no temp file left)", len(entries))
	}
	back, err := runjournal.Read(path)
	if err != nil || back.Items[0].Status != runjournal.Done {
		t.Errorf("Read = %+v, %v, want the saved status", back, err)
	}
}

func TestPathLivesBesideTheWorkspaceListNotUnderTheWorkspace(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ws := t.TempDir()
	p, err := runjournal.Path(ws, "scan")
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(p, ws) {
		t.Errorf("Path(%s) = %s, want it outside the Map folder", ws, p)
	}
	if want := filepath.Join(home, ".atlas", "runs") + string(filepath.Separator); !strings.HasPrefix(p, want) {
		t.Errorf("Path = %s, want it under %s, the folder holding workspaces.yaml", p, want)
	}
	p2, err := runjournal.Path(t.TempDir(), "scan")
	if err != nil {
		t.Fatalf("runjournal.Path(second Workspace): %v", err)
	}
	if p == p2 {
		t.Errorf("two Workspaces share the journal path %s", p)
	}
}

func TestSaveTightensAWiderJournalFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "runs", "abc")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll: %v", err)
	}
	if err := runjournal.New(filepath.Join(dir, "scan.json"), "scan", "/maps/acme", nil).Save(); err != nil {
		t.Fatal(err)
	}
	di, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("os.Stat(journal folder): %v", err)
	}
	if di.Mode().Perm()&0o077 != 0 {
		t.Errorf("journal folder mode = %v, want no group or world access", di.Mode().Perm())
	}
}
