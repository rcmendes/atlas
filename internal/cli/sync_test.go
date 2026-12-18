package cli_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
)

func TestSyncClonesTheMissingCoreRepositories(t *testing.T) {
	orders, billing := remoteRepo(t, "orders"), remoteRepo(t, "billing")
	ws, _ := cloneWorkspace(t, cli.WorkspaceProfile{Core: []string{orders, billing}})
	root := t.TempDir()

	code, _, errOut := runCLI([]string{"-C", ws, "sync", "--root", root}, "")
	if code != 0 {
		t.Fatalf("atlas sync --root %s = %d, %s", root, code, errOut)
	}
	if got, want := dirEntries(t, root), []string{"billing", "orders"}; !slices.Equal(got, want) {
		t.Errorf("atlas sync left %q in the clone folder, want %q", got, want)
	}
	if got := git(t, filepath.Join(root, "orders"), "log", "-1", "--format=%s"); got != "init" {
		t.Errorf("clone orders: last commit %q, want init", got)
	}
}

// advance commits a new file to the remote at url, as a teammate's push would.
func advance(t *testing.T, url, file string) {
	t.Helper()
	dir := strings.TrimPrefix(url, "file://localhost")
	write(t, filepath.Join(dir, file), file+"\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "add "+file)
}

// syncedClones runs a first atlas sync into a new clone folder and returns it.
func syncedClones(t *testing.T, ws string) string {
	t.Helper()
	root := t.TempDir()
	if code, _, errOut := runCLI([]string{"-C", ws, "sync", "--root", root}, ""); code != 0 {
		t.Fatalf("first atlas sync --root %s = %d, %s", root, code, errOut)
	}
	return root
}

func TestSyncFastForwardsACloneBehindItsUpstream(t *testing.T) {
	orders := remoteRepo(t, "orders")
	ws, _ := cloneWorkspace(t, cli.WorkspaceProfile{Core: []string{orders}})
	root := syncedClones(t, ws)
	advance(t, orders, "NEW.md")

	code, _, errOut := runCLI([]string{"-C", ws, "sync"}, "")
	if code != 0 {
		t.Fatalf("atlas sync = %d, %s", code, errOut)
	}
	if got := git(t, filepath.Join(root, "orders"), "log", "-1", "--format=%s"); got != "add NEW.md" {
		t.Errorf("clone orders after atlas sync: last commit %q, want %q", got, "add NEW.md")
	}
	if !strings.Contains(errOut, "result=fast-forwarded") {
		t.Errorf("atlas sync logged %q, want orders fast-forwarded", errOut)
	}
}
