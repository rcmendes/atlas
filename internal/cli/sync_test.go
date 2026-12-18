package cli_test

import (
	"path/filepath"
	"slices"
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
