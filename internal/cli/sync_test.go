package cli_test

import (
	"maps"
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

// workTree is tree without .git, whose bookkeeping (FETCH_HEAD, remote refs) a fetch may write.
func workTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := tree(t, dir)
	gitDir := filepath.Join(dir, ".git")
	for p := range out {
		if p == gitDir || strings.HasPrefix(p, gitDir+string(filepath.Separator)) {
			delete(out, p)
		}
	}
	return out
}

func TestSyncSkipsAndNamesACloneItMustNotTouch(t *testing.T) {
	for _, c := range []struct {
		name   string
		reason string
		prep   func(t *testing.T, clone string)
	}{
		{"uncommitted changes", "uncommitted changes", func(t *testing.T, clone string) {
			write(t, filepath.Join(clone, "README.md"), "edited\n")
		}},
		{"diverged branch", "diverged", func(t *testing.T, clone string) {
			write(t, filepath.Join(clone, "LOCAL.md"), "local\n")
			git(t, clone, "add", ".")
			git(t, clone, "commit", "-q", "-m", "local")
		}},
		{"detached HEAD", "detached HEAD", func(t *testing.T, clone string) {
			git(t, clone, "checkout", "-q", "--detach")
		}},
		{"no upstream", "no upstream", func(t *testing.T, clone string) {
			git(t, clone, "checkout", "-q", "-b", "mine")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			orders := remoteRepo(t, "orders")
			ws, _ := cloneWorkspace(t, cli.WorkspaceProfile{Core: []string{orders}})
			clone := filepath.Join(syncedClones(t, ws), "orders")
			c.prep(t, clone)
			advance(t, orders, "NEW.md")
			before, head := workTree(t, clone), git(t, clone, "rev-parse", "HEAD")

			code, _, errOut := runCLI([]string{"-C", ws, "sync"}, "")
			if code != 0 {
				t.Fatalf("atlas sync with %s = %d, %s; want zero, a skip is not a failure", c.name, code, errOut)
			}
			if !strings.Contains(errOut, "folder=orders result=skipped") || !strings.Contains(errOut, c.reason) {
				t.Errorf("atlas sync with %s logged %q, want orders skipped naming %q", c.name, errOut, c.reason)
			}
			if after := workTree(t, clone); !maps.Equal(before, after) {
				t.Errorf("atlas sync with %s changed the clone's files:\nbefore %v\nafter  %v", c.name, before, after)
			}
			if got := git(t, clone, "rev-parse", "HEAD"); got != head {
				t.Errorf("atlas sync with %s moved HEAD to %s, want %s", c.name, got, head)
			}
		})
	}
}

func TestSyncWithNoUpstreamChangesChangesNothingAndExitsZero(t *testing.T) {
	ws, _ := cloneWorkspace(t, cli.WorkspaceProfile{Core: []string{remoteRepo(t, "orders"), remoteRepo(t, "billing")}})
	root := syncedClones(t, ws)
	before := map[string]string{}
	for _, folder := range []string{"orders", "billing"} {
		maps.Copy(before, workTree(t, filepath.Join(root, folder)))
		before[folder+" HEAD"] = git(t, filepath.Join(root, folder), "rev-parse", "HEAD")
	}

	code, _, errOut := runCLI([]string{"-C", ws, "sync"}, "")
	if code != 0 {
		t.Fatalf("atlas sync with no upstream changes = %d, %s", code, errOut)
	}
	if strings.Contains(errOut, "result=cloned") || strings.Contains(errOut, "fast-forwarded") ||
		strings.Count(errOut, `result="up to date"`) != 2 {
		t.Errorf("atlas sync with no upstream changes logged %q, want both clones up to date and nothing cloned", errOut)
	}
	after := map[string]string{}
	for _, folder := range []string{"orders", "billing"} {
		maps.Copy(after, workTree(t, filepath.Join(root, folder)))
		after[folder+" HEAD"] = git(t, filepath.Join(root, folder), "rev-parse", "HEAD")
	}
	if !maps.Equal(before, after) {
		t.Errorf("atlas sync with no upstream changes changed the clones:\nbefore %v\nafter  %v", before, after)
	}
	if got, want := dirEntries(t, root), []string{"billing", "orders"}; !slices.Equal(got, want) {
		t.Errorf("atlas sync left %q in the clone folder, want %q", got, want)
	}
}

func TestSyncWithAProfileFastForwardsOnlyItsCoreRepositories(t *testing.T) {
	orders, web := remoteRepo(t, "orders"), remoteRepo(t, "web")
	ws, _ := cloneWorkspace(t,
		cli.WorkspaceProfile{Name: "payments", Core: []string{orders}},
		cli.WorkspaceProfile{Name: "front", Core: []string{web}})
	root := syncedClones(t, ws)
	advance(t, orders, "NEW.md")
	advance(t, web, "NEW.md")

	code, _, errOut := runCLI([]string{"-C", ws, "sync", "--profile", "payments"}, "")
	if code != 0 {
		t.Fatalf("atlas sync --profile payments = %d, %s", code, errOut)
	}
	if got := git(t, filepath.Join(root, "orders"), "log", "-1", "--format=%s"); got != "add NEW.md" {
		t.Errorf("clone orders after atlas sync --profile payments: last commit %q, want %q", got, "add NEW.md")
	}
	if got := git(t, filepath.Join(root, "web"), "log", "-1", "--format=%s"); got != "init" {
		t.Errorf("clone web after atlas sync --profile payments: last commit %q, want init (not in the profile)", got)
	}
}
