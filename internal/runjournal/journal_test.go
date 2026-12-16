package runjournal_test

import (
	"os"
	"os/exec"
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

func TestPathIsTheSameThroughASymlinkToTheMapFolder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatalf("os.Symlink(%s, %s): %v", real, link, err)
	}
	want, err := runjournal.Path(real, "scan")
	if err != nil {
		t.Fatalf("runjournal.Path(%s): %v", real, err)
	}
	got, err := runjournal.Path(link, "scan")
	if err != nil {
		t.Fatalf("runjournal.Path(%s): %v", link, err)
	}
	if got != want {
		t.Errorf("Path(symlink) = %s, want %s, the path of the folder it points at", got, want)
	}
}

func TestReturnInFlightToPendingKeepsFinishedAndFailedItems(t *testing.T) {
	j := runjournal.New(filepath.Join(t.TempDir(), "scan.json"), "scan", "/maps/acme", []string{"acme/a", "acme/b", "acme/c"})
	j.Items[0].Status = runjournal.Done
	j.Items[1].Status = runjournal.InProgress
	j.Items[2].Status = runjournal.Failed
	j.ReturnInFlightToPending()
	want := []runjournal.Status{runjournal.Done, runjournal.Pending, runjournal.Failed}
	for i, it := range j.Items {
		if it.Status != want[i] {
			t.Errorf("item %s status = %s, want %s", it.Name, it.Status, want[i])
		}
	}
}

func TestBasisIsSavedWithTheJournal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scan.json")
	j := runjournal.New(path, "scan", "/maps/acme", nil)
	j.Basis = "abc123"
	if err := j.Save(); err != nil {
		t.Fatal(err)
	}
	back, err := runjournal.Read(path)
	if err != nil {
		t.Fatalf("runjournal.Read(%s): %v", path, err)
	}
	if back.Basis != "abc123" {
		t.Errorf("Read.Basis = %q, want abc123", back.Basis)
	}
}

func TestActiveIsTrueOnlyWhileTheOwningProcessLives(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatalf("run a short-lived process to get a dead process id: %v", err)
	}
	cases := []struct {
		name  string
		owner *runjournal.Owner
		want  bool
	}{
		{"no owner", nil, false},
		{"this process", &runjournal.Owner{PID: os.Getpid()}, true},
		{"a process that exited", &runjournal.Owner{PID: cmd.Process.Pid}, false},
	}
	for _, c := range cases {
		j := runjournal.New(filepath.Join(t.TempDir(), "scan.json"), "scan", "/maps/acme", nil)
		j.Owner = c.owner
		if got := j.Active(); got != c.want {
			t.Errorf("Active() with %s as owner = %v, want %v", c.name, got, c.want)
		}
	}
}
