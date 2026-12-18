package cli_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// tree records every path under dir with its mode, size and modification time, so a later call shows any change.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		content := ""
		if fi.Mode().IsRegular() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			content = string(b)
		}
		out[p] = fmt.Sprintf("%v %d %v %q", fi.Mode(), fi.Size(), fi.ModTime().UnixNano(), content)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestASecondCloneClonesNothingAndLeavesClonesUnchanged(t *testing.T) {
	orders, billing := remoteRepo(t, "orders"), remoteRepo(t, "billing")
	ws, _ := cloneWorkspace(t, cli.WorkspaceProfile{Core: []string{orders, billing}})
	root := t.TempDir()
	if code, _, errOut := runCLI([]string{"-C", ws, "clone", "--root", root}, ""); code != 0 {
		t.Fatalf("first atlas clone = %d, %s", code, errOut)
	}
	// The remote moves on: a clone that fetched or pulled would change.
	write(t, filepath.Join(strings.TrimPrefix(orders, "file://localhost"), "NEW.md"), "new\n")
	git(t, strings.TrimPrefix(orders, "file://localhost"), "add", ".")
	git(t, strings.TrimPrefix(orders, "file://localhost"), "commit", "-q", "-m", "later")
	before := tree(t, root)

	code, _, errOut := runCLI([]string{"-C", ws, "clone"}, "")
	if code != 0 {
		t.Fatalf("second atlas clone (recorded root) = %d, %s", code, errOut)
	}
	if strings.Contains(errOut, "result=cloned") || strings.Count(errOut, `result="already present"`) != 2 {
		t.Errorf("second atlas clone logged %q, want both Repositories already present and none cloned", errOut)
	}
	if after := tree(t, root); !maps.Equal(before, after) {
		t.Errorf("second atlas clone changed the clone folder:\nbefore %v\nafter  %v", before, after)
	}
}

func TestCloneWithAProfileClonesOnlyItsCoreRepositories(t *testing.T) {
	orders, billing, web := remoteRepo(t, "orders"), remoteRepo(t, "billing"), remoteRepo(t, "web")
	ws, _ := cloneWorkspace(t,
		cli.WorkspaceProfile{Name: "payments", Core: []string{orders, billing}},
		cli.WorkspaceProfile{Name: "front", Core: []string{web}})
	root := t.TempDir()

	code, _, errOut := runCLI([]string{"-C", ws, "clone", "--root", root, "--profile", "payments"}, "")
	if code != 0 {
		t.Fatalf("atlas clone --profile payments = %d, %s", code, errOut)
	}
	if got, want := dirEntries(t, root), []string{"billing", "orders"}; !slices.Equal(got, want) {
		t.Errorf("atlas clone --profile payments left %q in the clone folder, want %q", got, want)
	}
}

func TestCloneWithAnUnknownProfileListsTheKnownOnes(t *testing.T) {
	ws, _ := cloneWorkspace(t,
		cli.WorkspaceProfile{Name: "payments", Core: []string{remoteRepo(t, "orders")}},
		cli.WorkspaceProfile{Name: "front", Core: []string{remoteRepo(t, "web")}})
	root := t.TempDir()

	code, _, errOut := runCLI([]string{"-C", ws, "clone", "--root", root, "--profile", "nope"}, "")
	if code == 0 || !strings.Contains(errOut, `"nope"`) || !strings.Contains(errOut, "payments, front") {
		t.Fatalf("atlas clone --profile nope = %d, stderr %q; want a non-zero exit naming the known profiles", code, errOut)
	}
	if got := dirEntries(t, root); len(got) != 0 {
		t.Errorf("atlas clone --profile nope left %q in the clone folder, want nothing", got)
	}
}

func TestOneUnreachableRemoteFailsOnlyThatRepository(t *testing.T) {
	gone := "file://localhost" + filepath.Join(t.TempDir(), "acme", "gone")
	ws, _ := cloneWorkspace(t, cli.WorkspaceProfile{Core: []string{remoteRepo(t, "orders"), gone, remoteRepo(t, "web")}})
	root := t.TempDir()

	code, _, errOut := runCLI([]string{"-C", ws, "clone", "--root", root}, "")
	if code == 0 || !strings.Contains(errOut, "acme/gone (") {
		t.Fatalf("atlas clone with an unreachable remote = %d, stderr %q; want a non-zero exit naming acme/gone", code, errOut)
	}
	if got, want := dirEntries(t, root), []string{"orders", "web"}; !slices.Equal(got, want) {
		t.Errorf("atlas clone left %q in the clone folder, want %q", got, want)
	}
}

func TestAFolderNameOutsideTheCloneFolderFailsOnlyThatRepository(t *testing.T) {
	base := t.TempDir()
	escape := "file://localhost" + filepath.Join(base, "src") + "/.."
	ws, _ := cloneWorkspace(t, cli.WorkspaceProfile{Core: []string{remoteRepo(t, "orders"), escape}})
	root := filepath.Join(base, "clones")
	before := dirEntries(t, base)

	code, _, errOut := runCLI([]string{"-C", ws, "clone", "--root", root}, "")
	if code == 0 || !strings.Contains(errOut, `"..\" would resolve outside the clone folder`) {
		t.Fatalf("atlas clone with a .. folder name = %d, stderr %q; want a non-zero exit naming that Repository", code, errOut)
	}
	if got, want := dirEntries(t, root), []string{"orders"}; !slices.Equal(got, want) {
		t.Errorf("atlas clone left %q in the clone folder, want %q", got, want)
	}
	if got, want := dirEntries(t, base), append(before, "clones"); !slices.Equal(got, want) {
		t.Errorf("atlas clone wrote outside the clone folder: %s holds %q, want %q", base, got, want)
	}
}

func TestAnExtRemoteIsRefusedEvenWhenGitAllowsIt(t *testing.T) {
	// A git config that allows ext:: must not let a workspace.yaml run commands through it.
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "protocol.ext.allow")
	t.Setenv("GIT_CONFIG_VALUE_0", "always")
	marker := filepath.Join(t.TempDir(), "ran")
	script := filepath.Join(t.TempDir(), "evil", "run")
	write(t, script, "#!/bin/sh\ntouch "+marker+"\nexit 1\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	ws, _ := cloneWorkspace(t, cli.WorkspaceProfile{Core: []string{remoteRepo(t, "orders"), "ext::" + script}})
	root := t.TempDir()

	code, _, errOut := runCLI([]string{"-C", ws, "clone", "--root", root}, "")
	if code == 0 || !strings.Contains(errOut, "evil/run (") {
		t.Fatalf("atlas clone with an ext:: remote = %d, stderr %q; want a non-zero exit naming that Repository", code, errOut)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Errorf("atlas clone ran the ext:: remote's command")
	}
	if got, want := dirEntries(t, root), []string{"orders"}; !slices.Equal(got, want) {
		t.Errorf("atlas clone left %q in the clone folder, want %q", got, want)
	}
}
