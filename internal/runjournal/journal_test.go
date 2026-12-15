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
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("journal folder holds %d files, want only the journal (no temp file left)", len(entries))
	}
	back, err := runjournal.Read(path)
	if err != nil || back.Items[0].Status != runjournal.Done {
		t.Errorf("Read = %+v, %v, want the saved status", back, err)
	}
}

func TestPathLivesUnderTheUserCacheNotUnderTheWorkspace(t *testing.T) {
	ws := t.TempDir()
	p, err := runjournal.Path(ws, "scan")
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(p, ws) {
		t.Errorf("Path(%s) = %s, want it outside the Map folder", ws, p)
	}
	p2, _ := runjournal.Path(t.TempDir(), "scan")
	if p == p2 {
		t.Errorf("two Workspaces share the journal path %s", p)
	}
}
