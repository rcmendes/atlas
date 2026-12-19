package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type listEntry struct {
	Name         string   `yaml:"name"`
	Home         string   `yaml:"home"`
	Path         string   `yaml:"path"`
	Repositories []string `yaml:"repositories"`
	Root         string   `yaml:"root"`
}

func workspaceList(t *testing.T, home string) map[string]listEntry {
	t.Helper()
	var reg struct {
		Workspaces []listEntry `yaml:"workspaces"`
	}
	if err := yaml.Unmarshal([]byte(read(t, filepath.Join(home, ".atlas", "workspaces.yaml"))), &reg); err != nil {
		t.Fatal(err)
	}
	out := map[string]listEntry{}
	for _, e := range reg.Workspaces {
		out[e.Name] = e
	}
	return out
}

// productRoot is a folder of clones holding one scannable Repository of the given org.
func productRoot(t *testing.T, org, repo string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), org)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	dir := initRepo(t, root, repo, "git@github.com:"+org+"/"+repo+".git")
	write(t, filepath.Join(dir, "Cargo.toml"), "[package]\nname = \""+repo+"-api\"\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "init")
	return root
}

// sameDir compares folders through symlinks, as git reports them (/var is /private/var on macOS).
func sameDir(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

func TestSetupOfTwoWorkspacesKeepsBothReachableThroughOneSkill(t *testing.T) {
	home := setupHome(t)
	acme, globex := setupRoot(t), productRoot(t, "globex", "shop")
	skill := filepath.Join(home, ".claude", "skills", "atlas", "SKILL.md")

	if code, out, errOut := runCLI([]string{"setup", acme, "--yes"}, ""); code != 0 {
		t.Fatalf("acme, exit %d: %s %s", code, out, errOut)
	}
	first := read(t, skill)
	if code, out, errOut := runCLI([]string{"setup", globex, "--yes"}, ""); code != 0 {
		t.Fatalf("globex, exit %d: %s %s", code, out, errOut)
	}
	if read(t, skill) != first {
		t.Error("the second setup rewrote the skill; it must not name a Workspace")
	}
	if strings.Contains(first, "acme") {
		t.Error("the skill names a Workspace")
	}
	list := workspaceList(t, home)
	for name, root := range map[string]string{"acme": acme, "globex": globex} {
		e, ok := list[name]
		want := filepath.Join(home, ".atlas", name)
		switch {
		case !ok:
			t.Errorf("%s is not in the Workspace list: %v", name, list)
		case e.Home != want || e.Path != "." || e.Root != root || len(e.Repositories) == 0:
			t.Errorf("%s entry = %+v; want home %s, path ., root %s and its repositories", name, e, want, root)
		}
		if _, err := os.Stat(filepath.Join(want, "map.json")); err != nil {
			t.Errorf("%s has no Map at %s: %v", name, want, err)
		}
	}
}

func TestSetupRefusesAWorkspaceNameListedForAnotherMapHome(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	list := filepath.Join(home, ".atlas", "workspaces.yaml")
	write(t, list, "workspaces:\n  - name: acme\n    home: git@github.com:other/map.git\n    path: .\n    repositories: [git@github.com:other/api.git]\n")

	code, _, errOut := runCLI([]string{"setup", root, "--yes"}, "")
	if code == 0 || !strings.Contains(errOut, "--name") {
		t.Fatalf("a taken name should be refused with a --name hint, exit %d: %s", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(home, ".atlas", "acme", "workspace.yaml")); err == nil {
		t.Error("a refused setup wrote the Map folder")
	}
	if code, out, errOut := runCLI([]string{"setup", root, "--yes", "--name", "acme-work"}, ""); code != 0 {
		t.Fatalf("--name should get past the clash, exit %d: %s %s", code, out, errOut)
	}
	if got := workspaceList(t, home); got["acme"].Home != "git@github.com:other/map.git" || got["acme-work"].Root != root {
		t.Errorf("Workspace list = %+v", got)
	}
}

func TestSetupMovesALegacyNestedMapFolderUpWithItsHistory(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	legacy := filepath.Join(home, ".atlas", "acme", "acme")
	write(t, filepath.Join(legacy, "workspace.yaml"), profileYAML("git@github.com:acme/billing.git", "git@github.com:acme/orders.git"))
	write(t, filepath.Join(legacy, "profiles", "kept.json"), "{}\n")
	git(t, filepath.Dir(legacy), "init", "-q", "-b", "main", legacy)
	git(t, legacy, "add", ".")
	git(t, legacy, "commit", "-q", "-m", "legacy Map")
	// v0.16 `install --map <dir>` listed the nested folder itself.
	write(t, filepath.Join(home, ".atlas", "workspaces.yaml"), "workspaces:\n  - name: acme\n    home: "+legacy+"\n    path: .\n    repositories: [git@github.com:acme/orders.git]\n")

	code, out, errOut := runCLI([]string{"setup", root, "--yes"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	ws := filepath.Join(home, ".atlas", "acme")
	if _, err := os.Stat(legacy); err == nil {
		t.Error("the nested Map folder is still there")
	}
	if _, err := os.Stat(filepath.Join(ws, "profiles", "kept.json")); err != nil {
		t.Errorf("the legacy Map's files were not moved up: %v", err)
	}
	if !strings.Contains(git(t, ws, "log", "--format=%s"), "legacy Map") {
		t.Error("the legacy Map's history was lost")
	}
	if !strings.Contains(out, "moved") {
		t.Errorf("setup should say it moved the Map:\n%s", out)
	}
	if got := workspaceList(t, home)["acme"].Home; got != ws {
		t.Errorf("the entry still lists %q, want the moved Map folder %s", got, ws)
	}
}

func TestSetupInRepositoryRecordsTheHostRemoteAndScanRoot(t *testing.T) {
	home := setupHome(t)
	root := monoRoot(t)
	if code, out, errOut := runCLI([]string{"setup", root, "--yes"}, ""); code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	e := workspaceList(t, home)["acme"]
	if e.Home != "git@github.com:acme/acme.git" || e.Path != ".atlas" || !sameDir(e.Root, filepath.Dir(root)) {
		t.Errorf("entry = %+v; want the host remote, path .atlas and root %s", e, filepath.Dir(root))
	}
}

func TestPublishAfterSetupRepointsTheWorkspaceListEntry(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	if code, out, errOut := runCLI([]string{"setup", root, "--yes"}, ""); code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	bare := bareRemote(t)
	if code, out, errOut := runCLI([]string{"publish", "acme", bare, "--yes"}, ""); code != 0 {
		t.Fatalf("publish, exit %d: %s %s", code, out, errOut)
	}
	// The remote is a local folder here, so it is listed as a file:// URL the skill clones.
	if got := workspaceList(t, home)["acme"].Home; got != "file://localhost"+bare {
		t.Errorf("entry home = %q, want the published remote file://localhost%s", got, bare)
	}
	// A re-run after publishing updates the same entry instead of refusing the name.
	if code, out, errOut := runCLI([]string{"setup", root, "--yes"}, ""); code != 0 {
		t.Fatalf("re-run after publishing, exit %d: %s %s", code, out, errOut)
	}
	if got := workspaceList(t, home)["acme"].Home; got != "file://localhost"+bare {
		t.Errorf("re-run changed the entry home to %q", got)
	}
}

func TestSetupStoppedByAMissingCloneStillListsTheMovedMapAndInstallsTheSkill(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	legacy := filepath.Join(home, ".atlas", "acme", "acme")
	// The v0.16 Map lists a Repository with no clone on this machine, so the scan will stop.
	write(t, filepath.Join(legacy, "workspace.yaml"), profileYAML("git@github.com:acme/billing.git", "git@github.com:acme/orders.git", "git@github.com:acme/legacy.git"))
	git(t, filepath.Dir(legacy), "init", "-q", "-b", "main", legacy)
	git(t, legacy, "add", ".")
	git(t, legacy, "commit", "-q", "-m", "legacy Map")
	skill := filepath.Join(home, ".claude", "skills", "atlas", "SKILL.md")
	write(t, skill, "- Workspace: `acme`\n- Workspace folder: `~/.atlas/acme/acme`\n")

	if code, out, errOut := runCLI([]string{"setup", root, "--yes"}, ""); code == 0 || !strings.Contains(errOut, "could not be opened") {
		t.Fatalf("the scan should stop on the missing clone, exit %d: %s %s", code, out, errOut)
	}
	ws := filepath.Join(home, ".atlas", "acme")
	if got := workspaceList(t, home)["acme"]; got.Home != ws || got.Root != root {
		t.Errorf("entry = %+v; want the moved Map folder %s and root %s", got, ws, root)
	}
	if strings.Contains(read(t, skill), "Workspace folder") {
		t.Error("the v0.16 skill still points at the moved folder")
	}
}

func TestSetupRefusesToWriteIntoAMapThisMachineJoined(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	// `atlas join` cloned the team's Map to ~/.atlas/acme and listed it without a scan root.
	joined := filepath.Join(home, ".atlas", "acme")
	write(t, filepath.Join(joined, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git"))
	git(t, filepath.Dir(joined), "init", "-q", "-b", "main", joined)
	git(t, joined, "remote", "add", "origin", "git@github.com:acme/map.git")
	git(t, joined, "add", ".")
	git(t, joined, "commit", "-q", "-m", "team Map")
	write(t, filepath.Join(home, ".atlas", "workspaces.yaml"), "workspaces:\n  - name: acme\n    home: git@github.com:acme/map.git\n    path: .\n    repositories: [git@github.com:acme/orders.git]\n")

	code, _, errOut := runCLI([]string{"setup", root, "--yes"}, "")
	if code == 0 || !strings.Contains(errOut, "joined") || !strings.Contains(errOut, "--name") {
		t.Fatalf("setup over a joined Map should refuse with a --name hint, exit %d: %s", code, errOut)
	}
	if got := git(t, joined, "log", "--format=%s"); got != "team Map" {
		t.Errorf("the joined Map changed: %q", got)
	}
	if code, out, errOut := runCLI([]string{"setup", root, "--yes", "--name", "acme-mine"}, ""); code != 0 {
		t.Fatalf("--name should set up a Map of your own, exit %d: %s %s", code, out, errOut)
	}
}

func TestSetupOnAnOldFormLegacyMapRefusesBeforeMovingAnything(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	legacy := filepath.Join(home, ".atlas", "acme", "acme")
	write(t, filepath.Join(legacy, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\n")
	git(t, filepath.Dir(legacy), "init", "-q", "-b", "main", legacy)
	git(t, legacy, "add", ".")
	git(t, legacy, "commit", "-q", "-m", "legacy Map")
	list := filepath.Join(home, ".atlas", "workspaces.yaml")
	before := "workspaces:\n  - name: acme\n    home: " + legacy + "\n    path: .\n    repositories: [git@github.com:acme/orders.git]\n"
	write(t, list, before)

	code, out, errOut := runCLI([]string{"setup", root, "--yes"}, "")
	if code == 0 || !strings.Contains(errOut, "old form") {
		t.Fatalf("setup on an old-form workspace.yaml: exit %d, want a refusal naming the old form: %s %s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(legacy, "workspace.yaml")); err != nil {
		t.Errorf("the refused setup moved the legacy Map folder: %v", err)
	}
	if got := read(t, list); got != before {
		t.Errorf("the refused setup changed the Workspace list:\n%s\nwant:\n%s", got, before)
	}
}
