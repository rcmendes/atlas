package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// listedAcme sets up the dedicated acme Workspace and returns its home, folder of clones and Map folder.
func listedAcme(t *testing.T) (home, root, ws string) {
	t.Helper()
	home = setupHome(t)
	root = setupRoot(t)
	if code, out, errOut := runCLI([]string{"setup", root, "--yes"}, ""); code != 0 {
		t.Fatalf("setup, exit %d: %s %s", code, out, errOut)
	}
	return home, root, filepath.Join(home, ".atlas", "acme")
}

func TestCommandsFindTheWorkspaceFromTheCurrentFolder(t *testing.T) {
	_, root, ws := listedAcme(t)
	link := filepath.Join(t.TempDir(), "via-link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{
		"a clone":                   filepath.Join(root, "orders"),
		"a subfolder of a clone":    filepath.Join(root, "orders", ".git"),
		"the folder of clones":      root,
		"the folder through a link": link,
		"the Map folder":            ws,
		"a subfolder of the Map":    filepath.Join(ws, "units"),
	} {
		code, out, errOut := runCLI([]string{"-C", dir, "repos"}, "")
		if code != 0 || !strings.Contains(out, "git@github.com:acme/orders.git") {
			t.Errorf("from %s: exit %d, out %q, err %q", name, code, out, errOut)
		}
	}
}

func TestCommandsTakeAWorkspaceNameBeforeOrAfterTheirFlags(t *testing.T) {
	listedAcme(t)
	elsewhere := t.TempDir()
	if code, out, errOut := runCLI([]string{"-C", elsewhere, "repos", "acme"}, ""); code != 0 || !strings.Contains(out, "acme/orders") {
		t.Errorf("repos acme: exit %d, %q %q", code, out, errOut)
	}
	for _, args := range [][]string{{"enrich", "pending", "acme", "--all"}, {"enrich", "pending", "--all", "acme"}} {
		if code, out, errOut := runCLI(append([]string{"-C", elsewhere}, args...), ""); code != 0 || !strings.Contains(out, `"units"`) {
			t.Errorf("%v: exit %d, %q %q", args, code, out, errOut)
		}
	}
}

func TestNoMatchingWorkspaceNamesTheListedOnes(t *testing.T) {
	listedAcme(t)
	elsewhere := t.TempDir()
	code, _, errOut := runCLI([]string{"-C", elsewhere, "repos"}, "")
	if code == 0 || !strings.Contains(errOut, "acme") || !strings.Contains(errOut, "-C") {
		t.Errorf("want an error listing acme and suggesting -C, exit %d: %s", code, errOut)
	}
	if code, _, errOut := runCLI([]string{"repos", "globex"}, ""); code == 0 || !strings.Contains(errOut, "globex") || !strings.Contains(errOut, "acme") {
		t.Errorf("unknown name: exit %d: %s", code, errOut)
	}
	if code, _, errOut := runCLI([]string{"repos", "some/path"}, ""); code == 0 || !strings.Contains(errOut, "-C") {
		t.Errorf("a path given as a name should point at -C, exit %d: %s", code, errOut)
	}
}

func TestWorkspaceFlagIsGoneWithAOneLineHint(t *testing.T) {
	_, _, ws := listedAcme(t)
	code, _, errOut := runCLI([]string{"repos", "--workspace", ws}, "")
	if code == 0 || strings.Count(strings.TrimSpace(errOut), "\n") != 0 || !strings.Contains(errOut, "-C") {
		t.Errorf("want one line pointing at -C, exit %d:\n%s", code, errOut)
	}
}

func TestScanUsesTheRecordedScanRoot(t *testing.T) {
	_, root, _ := listedAcme(t)
	if code, out, errOut := runCLI([]string{"-C", filepath.Join(root, "billing"), "scan"}, ""); code != 0 {
		t.Fatalf("scan from a clone, no --root: exit %d: %s %s", code, out, errOut)
	}
	if code, out, errOut := runCLI([]string{"-C", t.TempDir(), "scan", "acme"}, ""); code != 0 {
		t.Fatalf("scan acme from elsewhere: exit %d: %s %s", code, out, errOut)
	}
}

func TestSetupWithNoArgumentsRerunsTheWorkspaceOfTheCurrentFolder(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	// The name chosen with --name must survive the bare re-run.
	if code, out, errOut := runCLI([]string{"setup", root, "--yes", "--name", "crew"}, ""); code != 0 {
		t.Fatalf("setup, exit %d: %s %s", code, out, errOut)
	}
	code, out, errOut := runCLI([]string{"-C", filepath.Join(root, "orders"), "setup", "--yes"}, "")
	if code != 0 || !strings.Contains(out, "Workspace crew:") {
		t.Fatalf("bare setup from a clone should re-run crew, exit %d: %s %s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(home, ".atlas", "orders")); err == nil {
		t.Error("bare setup from a clone created a Workspace for the clone")
	}
	fresh := productRoot(t, "globex", "shop")
	if code, out, errOut := runCLI([]string{"-C", fresh, "setup", "--yes"}, ""); code != 0 || !strings.Contains(out, "Workspace globex:") {
		t.Fatalf("bare setup in a new folder of clones should set it up, exit %d: %s %s", code, out, errOut)
	}
}

func TestSetupWithNoArgumentsStopsInsideAJoinedMap(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	write(t, filepath.Join(home, ".atlas", "workspaces.yaml"), "workspaces:\n  - name: shared\n    home: git@github.com:acme/map.git\n    path: .\n    repositories: [git@github.com:acme/orders.git]\n")
	code, _, errOut := runCLI([]string{"-C", filepath.Join(root, "orders"), "setup", "--yes"}, "")
	if code == 0 || !strings.Contains(errOut, "shared") {
		t.Errorf("a checkout of a joined Workspace should stop with its name, exit %d: %s", code, errOut)
	}
}

func TestInRepositoryMapIsFoundFromASubfolderOfTheHost(t *testing.T) {
	setupHome(t)
	root := monoRoot(t)
	if code, out, errOut := runCLI([]string{"setup", root, "--yes"}, ""); code != 0 {
		t.Fatalf("setup, exit %d: %s %s", code, out, errOut)
	}
	sub := filepath.Join(root, "src")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := runCLI([]string{"-C", sub, "repos"}, ""); code != 0 || !strings.Contains(out, "acme/acme") {
		t.Errorf("exit %d: %q %q", code, out, errOut)
	}
}

func TestSeveralWorkspacesListingTheRepositoryAskForAName(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	for _, n := range []string{"one", "two"} {
		write(t, filepath.Join(home, ".atlas", n, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n")
	}
	write(t, filepath.Join(home, ".atlas", "workspaces.yaml"), "workspaces:\n"+
		"  - name: one\n    home: "+filepath.Join(home, ".atlas", "one")+"\n    path: .\n    repositories: [git@github.com:acme/orders.git]\n"+
		"  - name: two\n    home: "+filepath.Join(home, ".atlas", "two")+"\n    path: .\n    repositories: [git@github.com:acme/orders.git]\n")
	code, _, errOut := runCLI([]string{"-C", filepath.Join(root, "orders"), "repos"}, "")
	if code == 0 || !strings.Contains(errOut, "one") || !strings.Contains(errOut, "two") {
		t.Errorf("want both Workspaces named, exit %d: %s", code, errOut)
	}
}
