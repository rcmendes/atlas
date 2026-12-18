package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
)

// remoteRepo makes a git repository with one commit at <tmp>/<folder>, standing in for a remote, and returns its
// file:// URL.
func remoteRepo(t *testing.T, folder string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), folder)
	git(t, t.TempDir(), "init", "-q", "-b", "main", dir)
	write(t, filepath.Join(dir, "README.md"), folder+"\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "init")
	return "file://localhost" + dir
}

// cloneWorkspace writes a Map folder named acme whose workspace.yaml lists profiles, with HOME in a temporary
// folder so the Workspace list is the test's own; it returns the Map folder and HOME.
func cloneWorkspace(t *testing.T, profiles ...cli.WorkspaceProfile) (ws, home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	ws = filepath.Join(t.TempDir(), "acme")
	write(t, filepath.Join(ws, "workspace.yaml"), cli.ProfilesYAML(profiles...))
	return ws, home
}

func TestCloneIntoAnEmptyRootClonesEveryCoreRepositoryAndRecordsTheRoot(t *testing.T) {
	orders, billing, web := remoteRepo(t, "orders"), remoteRepo(t, "billing"), remoteRepo(t, "web")
	ws, home := cloneWorkspace(t,
		cli.WorkspaceProfile{Name: "payments", Core: []string{orders, billing}},
		cli.WorkspaceProfile{Name: "front", Core: []string{billing, web}})
	root := t.TempDir()

	code, _, errOut := runCLI([]string{"-C", ws, "clone", "--root", root}, "")
	if code != 0 {
		t.Fatalf("atlas clone --root %s = %d, %s", root, code, errOut)
	}
	for _, folder := range []string{"orders", "billing", "web"} {
		if got := git(t, filepath.Join(root, folder), "log", "-1", "--format=%s"); got != "init" {
			t.Errorf("clone %s: last commit %q, want init", folder, got)
		}
	}
	if e, ok := workspaceList(t, home)["acme"]; !ok || !sameDir(e.Root, root) {
		t.Errorf("Workspace list entry acme = %+v (listed %v), want root %s", e, ok, root)
	}
}

func dirEntries(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names
}
