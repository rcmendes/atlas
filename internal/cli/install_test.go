package cli_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
)

func runInstall(t *testing.T, home string, args ...string) (int, string) {
	t.Helper()
	t.Setenv("HOME", home)
	// These tests exercise rendering and file placement with synthetic URLs; the validation
	// behavior of the git ls-remote seam itself is covered in package cli's install validation tests.
	defer cli.WithRunCmd(func(string, ...string) error { return nil })()
	var out, errb bytes.Buffer
	code := cli.RunIO(append([]string{"install"}, args...), strings.NewReader(""), &out, &errb)
	return code, out.String() + errb.String()
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInstallWritesSkillIntoEachFoundHarnessOnly(t *testing.T) {
	home := t.TempDir()
	for _, d := range []string{".claude", ".config/devin"} {
		os.MkdirAll(filepath.Join(home, d), 0o755)
	}
	code, out := runInstall(t, home, "--map", "git@github.com:acme/map.git", "--workspace", "work")
	if code != 0 {
		t.Fatal(out)
	}
	skill := read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md"))
	for _, want := range []string{"git@github.com:acme/map.git", "~/.atlas/work/work", "Workspace folder", "Playbook 1: Discovery", "Playbook 2: Impact analysis", "see-through", "two hops", "Pins", "Playbook 3: Scope definition", "Unknowns"} {
		if !strings.Contains(skill, want) {
			t.Errorf("skill lacks %q", want)
		}
	}
	if strings.Contains(skill, "{{") {
		t.Error("unreplaced placeholder")
	}
	cmd := read(t, filepath.Join(home, ".claude/commands/atlas-enrich.md"))
	if !strings.Contains(cmd, "atlas enrich pending") || !strings.Contains(cmd, "atlas enrich apply") {
		t.Error(cmd)
	}
	read(t, filepath.Join(home, ".config/devin/skills/atlas/SKILL.md"))
	read(t, filepath.Join(home, ".config/devin/skills/atlas-enrich/SKILL.md"))
	if _, err := os.Stat(filepath.Join(home, ".codex")); err == nil {
		t.Error("created folder of a harness that is not installed")
	}
}

func TestInstallRemotePullsTheWorkspaceFolderItself(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	code, out := runInstall(t, home, "--map", "git@github.com:acme/map.git", "--workspace", "work")
	if code != 0 {
		t.Fatal(out)
	}
	skill := read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md"))
	ws := filepath.Join(home, ".atlas", "work", "work")
	for _, want := range []string{"[ -d '" + ws + "'/.git ]", "git -C '" + ws + "' pull --ff-only", "git clone 'git@github.com:acme/map.git' '" + ws + "'"} {
		if !strings.Contains(skill, want) {
			t.Errorf("remote skill pull command lacks %q:\n%s", want, skill)
		}
	}
	if strings.Contains(skill, "Map checkout") {
		t.Error("the Workspace folder itself is the Map repository root:\n" + skill)
	}
	cmd := read(t, filepath.Join(home, ".claude/commands/atlas-enrich.md"))
	if !strings.Contains(cmd, "in `~/.atlas/work/work`") || strings.Contains(cmd, "Checkout") {
		t.Error("/atlas-enrich does not pull the Workspace folder itself:\n" + cmd)
	}
}

func TestInstallRemotePullsACustomWorkspaceFolderItself(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	custom := filepath.Join(home, "maps", "work")
	code, out := runInstall(t, home, "--map", "git@github.com:acme/map.git", "--workspace", custom)
	if code != 0 {
		t.Fatal(out)
	}
	skill := read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md"))
	for _, want := range []string{"[ -d '" + custom + "'/.git ]", "git -C '" + custom + "' pull --ff-only", "git clone 'git@github.com:acme/map.git' '" + custom + "'"} {
		if !strings.Contains(skill, want) {
			t.Errorf("remote skill pull command lacks %q:\n%s", want, skill)
		}
	}
	if strings.Contains(skill, filepath.Dir(custom)+"'/.git") {
		t.Error("skill pulls the parent of a custom Workspace folder:\n" + skill)
	}
}

func TestInstallWithoutMapWritesALocalOnlySkill(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	code, out := runInstall(t, home, "--workspace", "work")
	if code != 0 {
		t.Fatal(out)
	}
	skill := read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md"))
	for _, want := range []string{"local-only", "~/.atlas/work/work", ".atlas-scan", "modification time", "24 hours"} {
		if !strings.Contains(skill, want) {
			t.Errorf("local-only skill lacks %q:\n%s", want, skill)
		}
	}
	for _, unwanted := range []string{"git clone", "git pull", "CHANGE-ME", "{{"} {
		if strings.Contains(skill, unwanted) {
			t.Errorf("local-only skill contains %q:\n%s", unwanted, skill)
		}
	}
	cmd := read(t, filepath.Join(home, ".claude/commands/atlas-enrich.md"))
	if strings.Contains(cmd, "Commit and push") || strings.Contains(cmd, "git pull") || strings.Contains(cmd, "git clone") {
		t.Error("local /atlas-enrich must skip pull, commit and push:\n" + cmd)
	}
	if !strings.Contains(cmd, "local-only") {
		t.Error("local /atlas-enrich does not say the Map is local-only:\n" + cmd)
	}
}

func TestInstallWritesACustomWorkspacePathIntoTheSkill(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	custom := filepath.Join(home, "maps", "work")
	code, out := runInstall(t, home, "--map", "git@github.com:acme/map.git", "--workspace", custom)
	if code != 0 {
		t.Fatal(out)
	}
	skill := read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md"))
	if !strings.Contains(skill, "Workspace folder: `~/maps/work`") {
		t.Error("skill does not use the custom Workspace path:\n" + skill)
	}
	if strings.Contains(skill, "~/.atlas/work/work") {
		t.Error("skill fell back to the default path despite a custom Workspace:\n" + skill)
	}
	cmd := read(t, filepath.Join(home, ".claude/commands/atlas-enrich.md"))
	if !strings.Contains(cmd, custom) {
		t.Error("/atlas-enrich does not pass the custom Workspace path to the CLI:\n" + cmd)
	}
}

func TestInstallLogsStructuredCompletion(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	code, out := runInstall(t, home, "--map", "git@github.com:acme/map.git", "--workspace", "work")
	if code != 0 {
		t.Fatal(out)
	}
	for _, want := range []string{"level=INFO", `msg="install completed"`, "map=git@github.com:acme/map.git", "workspace=work"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestInstallHarnessFlagSelectsAndCodexPathIsVerified(t *testing.T) {
	home := t.TempDir()
	for _, d := range []string{".claude", ".codex", ".config/devin"} {
		os.MkdirAll(filepath.Join(home, d), 0o755)
	}
	code, out := runInstall(t, home, "--map", "git@github.com:acme/map.git", "--workspace", "work", "--harness", "claude,codex")
	if code != 0 {
		t.Fatal(out)
	}
	for _, want := range []string{
		".claude/skills/atlas/SKILL.md",
		".claude/commands/atlas-enrich.md",
		".agents/skills/atlas/SKILL.md",
		".agents/skills/atlas-enrich/SKILL.md",
	} {
		if _, err := os.Stat(filepath.Join(home, want)); err != nil {
			t.Errorf("missing %s: %v", want, err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".config/devin/skills")); err == nil {
		t.Error("wrote devin though --harness excluded it")
	}
	if _, err := os.Stat(filepath.Join(home, ".codex/skills")); err == nil {
		t.Error("wrote to the deprecated .codex/skills path")
	}
	for _, bad := range []string{"bogus", "claude,bogus"} {
		if code, _ := runInstall(t, home, "--map", "git@github.com:acme/map.git", "--workspace", "work", "--harness", bad); code == 0 {
			t.Errorf("--harness %q should fail", bad)
		}
	}
}

func TestInstallRejectsBadInputAndNoHarness(t *testing.T) {
	home := t.TempDir()
	if code, _ := runInstall(t, home, "--map", "git@github.com:acme/map.git", "--workspace", "work"); code == 0 {
		t.Error("no harness should fail")
	}
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	for _, args := range [][]string{{"--map", "nope", "--workspace", "work"}, {"--map", "https://h.com/m.git", "--workspace", "../x"}} {
		if code, _ := runInstall(t, home, args...); code == 0 {
			t.Errorf("%v should fail", args)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".claude/skills")); err == nil {
		t.Error("wrote despite invalid input")
	}
}

func TestInstallWithNoArgumentsWritesAWorkspaceAgnosticSkill(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	os.MkdirAll(filepath.Join(home, ".codex"), 0o755)
	code, out := runInstall(t, home)
	if code != 0 {
		t.Fatal(out)
	}
	skill := read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md"))
	for _, want := range []string{"git rev-parse --show-toplevel", ".atlas/workspace.yaml", "Never pull, clone or edit", "no Atlas Map was found", "local `.atlas/` always wins", "~/.atlas/workspaces.yaml", "ask which Workspace", "Last scanned SHA", "Playbook 3: Scope definition"} {
		if !strings.Contains(skill, want) {
			t.Errorf("skill lacks %q", want)
		}
	}
	for _, bad := range []string{"{{", "- Workspace: `"} {
		if strings.Contains(skill, bad) {
			t.Errorf("agnostic skill contains %q", bad)
		}
	}
	cmd := read(t, filepath.Join(home, ".claude/commands/atlas-enrich.md"))
	if !strings.Contains(cmd, ".atlas/workspace.yaml") || !strings.Contains(cmd, "atlas enrich pending") || strings.Contains(cmd, "{{") {
		t.Error(cmd)
	}
	for _, want := range []string{"symbolic-ref", "status --porcelain", "refuse", `add -- "$map"`, `map="$top/.atlas"`, "never treat the cache clone", "host Repository's default branch", "checkout's copy, not the cache clone", "workspaces.yaml", "push", "remote show origin", "only for an In-Repository Map", "dedicated Map repository", "local folder"} {
		if !strings.Contains(cmd, want) {
			t.Errorf("in-Repository /atlas-enrich lacks %q", want)
		}
	}
	skillEnrich := read(t, filepath.Join(home, ".agents/skills/atlas-enrich/SKILL.md"))
	if !strings.Contains(skillEnrich, `map="$top/.atlas"`) || !strings.Contains(skillEnrich, "never treat the cache clone") {
		t.Error("skill-form /atlas-enrich does not carry the in-Repository host rules:\n" + skillEnrich)
	}
}

func TestInstallWithNoArgumentsKeepsAnotherProductsSetup(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	if code, out := runInstall(t, home, "--workspace", "work"); code != 0 {
		t.Fatal(out)
	}
	before := read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md"))
	code, out := runInstall(t, home)
	if code != 0 {
		t.Fatal(out)
	}
	if read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md")) != before || !strings.Contains(out, "kept") {
		t.Errorf("overwrote a Workspace-specific skill: %s", out)
	}
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// gitRepoWith makes a git repository whose files are the given path->content pairs.
func gitRepoWith(t *testing.T, files map[string]string) (dir, url string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "maps")
	os.MkdirAll(dir, 0o755)
	gitRun(t, dir, "init", "-q", "-b", "main")
	for p, c := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755)
		os.WriteFile(filepath.Join(dir, p), []byte(c), 0o644)
	}
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "map")
	return dir, "file://localhost" + dir
}

const wsYAML = "repositories:\n  - git@github.com:acme/api.git\n  - https://github.com/acme/web.git\n"

func TestInstallMapRegistersAMapRepositoryWorkspaceAndRefreshes(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	dir, url := gitRepoWith(t, map[string]string{"work/workspace.yaml": wsYAML})
	if code, out := runInstall(t, home, "--map", url, "--path", "work"); code != 0 {
		t.Fatal(out)
	}
	reg := read(t, filepath.Join(home, ".atlas/workspaces.yaml"))
	for _, want := range []string{"name: work", "home: " + url, "path: work", "git@github.com:acme/api.git", "https://github.com/acme/web.git"} {
		if !strings.Contains(reg, want) {
			t.Errorf("registry lacks %q:\n%s", want, reg)
		}
	}
	read(t, filepath.Join(home, ".atlas/work/work/workspace.yaml"))
	// A new commit adds a Repository; re-running refreshes the entry instead of duplicating it.
	os.WriteFile(filepath.Join(dir, "work/workspace.yaml"), []byte(wsYAML+"  - git@github.com:acme/jobs.git\n"), 0o644)
	gitRun(t, dir, "commit", "-qam", "more")
	if code, out := runInstall(t, home, "--map", url, "--path", "work"); code != 0 {
		t.Fatal(out)
	}
	reg = read(t, filepath.Join(home, ".atlas/workspaces.yaml"))
	if !strings.Contains(reg, "acme/jobs.git") || strings.Count(reg, "name: work") != 1 {
		t.Errorf("entry not refreshed in place:\n%s", reg)
	}
	if !strings.Contains(read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md")), "workspaces.yaml") {
		t.Error("skill does not look the Workspace up in the list")
	}
}

func TestInstallMapRegistersADedicatedMapAtItsRepositoryRoot(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	dir, url := gitRepoWith(t, map[string]string{"workspace.yaml": wsYAML})
	if code, out := runInstall(t, home, "--map", url); code != 0 {
		t.Fatal(out)
	}
	reg := read(t, filepath.Join(home, ".atlas/workspaces.yaml"))
	for _, want := range []string{"name: maps", "home: " + url, "path: ."} {
		if !strings.Contains(reg, want) {
			t.Errorf("registry lacks %q:\n%s", want, reg)
		}
	}
	// The clone root is the Workspace folder itself: workspace.yaml sits at its top.
	read(t, filepath.Join(home, ".atlas/maps/workspace.yaml"))
	// A refresh pull of the same root picks up new Repositories.
	os.WriteFile(filepath.Join(dir, "workspace.yaml"), []byte(wsYAML+"  - git@github.com:acme/jobs.git\n"), 0o644)
	gitRun(t, dir, "commit", "-qam", "more")
	if code, out := runInstall(t, home, "--map", url); code != 0 {
		t.Fatal(out)
	}
	if reg := read(t, filepath.Join(home, ".atlas/workspaces.yaml")); !strings.Contains(reg, "acme/jobs.git") {
		t.Errorf("entry not refreshed:\n%s", reg)
	}
}

func TestInstallMapRegistersAnInRepositoryMapHostedInAnotherRepository(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	_, url := gitRepoWith(t, map[string]string{".atlas/workspace.yaml": wsYAML})
	if code, out := runInstall(t, home, "--map", url, "--path", ".atlas"); code != 0 {
		t.Fatal(out)
	}
	reg := read(t, filepath.Join(home, ".atlas/workspaces.yaml"))
	if !strings.Contains(reg, "name: maps") || !strings.Contains(reg, "path: .atlas") {
		t.Errorf("registry:\n%s", reg)
	}
	read(t, filepath.Join(home, ".atlas/maps/.atlas/workspace.yaml"))
}

func TestInstallMapLocalFolderIsUsedInPlace(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	dir := filepath.Join(t.TempDir(), "solo")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "workspace.yaml"), []byte(wsYAML), 0o644)
	if code, out := runInstall(t, home, "--map", dir); code != 0 {
		t.Fatal(out)
	}
	reg := read(t, filepath.Join(home, ".atlas/workspaces.yaml"))
	if !strings.Contains(reg, "name: solo") || !strings.Contains(reg, "home: "+dir) {
		t.Errorf("registry:\n%s", reg)
	}
	if _, err := os.Stat(filepath.Join(home, ".atlas/solo")); err == nil {
		t.Error("cloned a local folder")
	}
}

func TestInstallMapRejectsAMapWithoutWorkspaceYaml(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	_, url := gitRepoWith(t, map[string]string{"README.md": "x"})
	if code, _ := runInstall(t, home, "--map", url, "--path", "work"); code == 0 {
		t.Error("should fail")
	}
	if _, err := os.Stat(filepath.Join(home, ".atlas/workspaces.yaml")); err == nil {
		t.Error("registered a Workspace that has no Map")
	}
}

func TestInstallNameFlagNamesTheWorkspaceOfAnInRepositoryMap(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	mapDir := filepath.Join(home, ".atlas", "teramigo", "teramigo-hub", "atlas")
	code, out := runInstall(t, home, "--map", "git@github.com:acme/hub.git", "--workspace", mapDir, "--name", "teramigo")
	if code != 0 {
		t.Fatal(out)
	}
	skill := read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md"))
	for _, want := range []string{"Workspace: `teramigo`", "Workspace folder: `~/.atlas/teramigo/teramigo-hub/atlas`"} {
		if !strings.Contains(skill, want) {
			t.Errorf("skill lacks %q:\n%s", want, skill)
		}
	}
}

func TestInstallWithoutNameDoesNotCallAnInRepositoryMapFolderTheWorkspace(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	mapDir := filepath.Join(home, ".atlas", "teramigo", "teramigo-hub", "atlas")
	code, out := runInstall(t, home, "--map", "git@github.com:acme/hub.git", "--workspace", mapDir)
	if code != 0 {
		t.Fatal(out)
	}
	if skill := read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md")); !strings.Contains(skill, "Workspace: `teramigo-hub`") {
		t.Error("skill still names the in-repository folder as the Workspace:\n" + skill)
	}
}
