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
	return runAs(t, home, "install", args...)
}

func runJoin(t *testing.T, home string, args ...string) (int, string) {
	t.Helper()
	return runAs(t, home, "join", args...)
}

func runAs(t *testing.T, home, command string, args ...string) (int, string) {
	t.Helper()
	t.Setenv("HOME", home)
	// These tests exercise rendering and file placement with synthetic URLs; the validation
	// behavior of the git ls-remote seam itself is covered in package cli's join validation tests.
	defer cli.WithRunCmd(func(string, ...string) error { return nil })()
	var out, errb bytes.Buffer
	code := cli.RunIO(append([]string{command}, args...), strings.NewReader(""), &out, &errb)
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
	code, out := runInstall(t, home)
	if code != 0 {
		t.Fatal(out)
	}
	skill := read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md"))
	for _, want := range []string{"Map folder", "Playbook 1: Discovery", "Playbook 2: Impact analysis", "see-through", "transitively", "never in one mixed walk", "Pins", "Playbook 3: Scope definition", "Unknowns"} {
		if !strings.Contains(skill, want) {
			t.Errorf("skill lacks %q", want)
		}
	}
	if strings.Contains(skill, "{{") {
		t.Error("unreplaced placeholder")
	}
	cmd := read(t, filepath.Join(home, ".claude/commands/atlas-enrich.md"))
	if !strings.Contains(cmd, `atlas -C "$map" enrich pending`) || !strings.Contains(cmd, `atlas -C "$map" enrich apply`) {
		t.Error(cmd)
	}
	read(t, filepath.Join(home, ".config/devin/skills/atlas/SKILL.md"))
	read(t, filepath.Join(home, ".config/devin/skills/atlas-enrich/SKILL.md"))
	if _, err := os.Stat(filepath.Join(home, ".codex")); err == nil {
		t.Error("created folder of a harness that is not installed")
	}
}

func TestInstallLogsStructuredCompletion(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	code, out := runInstall(t, home)
	if code != 0 {
		t.Fatal(out)
	}
	for _, want := range []string{"level=INFO", `msg="install completed"`, "files=2"} {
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
	code, out := runInstall(t, home, "--harness", "claude,codex")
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
		if code, _ := runInstall(t, home, "--harness", bad); code == 0 {
			t.Errorf("--harness %q should fail", bad)
		}
	}
}

func TestInstallRejectsBadInputAndNoHarness(t *testing.T) {
	home := t.TempDir()
	if code, _ := runInstall(t, home); code == 0 {
		t.Error("no harness should fail")
	}
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	for _, args := range [][]string{{"--map", "nope"}, {"--path", "work"}, {"--name", "work"}, {"--workspace", "work"}} {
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
	for _, want := range []string{"git rev-parse --show-toplevel", ".atlas/workspace.yaml", "Never pull, clone or edit", "no Atlas Map was found", "local `.atlas/` always wins", "~/.atlas/workspaces.yaml", "ask which Workspace", "Last scanned SHA", "Playbook 3: Scope definition",
		"its `root` or inside it", "not in a git work tree", "<root>/<host>/<path>", "local-only Map", ".atlas-scan", "24 hours", "If `map.json` is missing"} {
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
	if !strings.Contains(cmd, ".atlas/workspace.yaml") || !strings.Contains(cmd, `atlas -C "$map" enrich pending`) || strings.Contains(cmd, "{{") {
		t.Error(cmd)
	}
	for _, want := range []string{"symbolic-ref", "status --porcelain", "refuse", `add -- "$map"`, `map="$top/.atlas"`, "never treat the cache clone", "host Repository's default branch", "checkout's copy, not the cache clone", "workspaces.yaml", "push", "remote show origin", "only for an In-Repository Map", "dedicated Map repository", "local folder", "do not commit or push", `git -C "$map" add -A`} {
		if !strings.Contains(cmd, want) {
			t.Errorf("in-Repository /atlas-enrich lacks %q", want)
		}
	}
	skillEnrich := read(t, filepath.Join(home, ".agents/skills/atlas-enrich/SKILL.md"))
	if !strings.Contains(skillEnrich, `map="$top/.atlas"`) || !strings.Contains(skillEnrich, "never treat the cache clone") {
		t.Error("skill-form /atlas-enrich does not carry the in-Repository host rules:\n" + skillEnrich)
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

var wsYAML = profileYAML("git@github.com:acme/api.git", "https://github.com/acme/web.git")

// gitRepoHostingMap makes a Repository whose .atlas/workspace.yaml lists the Repository itself, as an
// In-Repository Map's host must be a Core Repository.
func gitRepoHostingMap(t *testing.T) string {
	t.Helper()
	dir, url := gitRepoWith(t, map[string]string{".atlas/workspace.yaml": wsYAML})
	hosted := profileYAML("git@github.com:acme/api.git", "https://github.com/acme/web.git", url)
	if err := os.WriteFile(filepath.Join(dir, ".atlas/workspace.yaml"), []byte(hosted), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "commit", "-qam", "host is core")
	return url
}

func TestInstallMapPointsAtJoin(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	if code, out := runInstall(t, home, "--map", "git@github.com:acme/map.git"); code == 0 || !strings.Contains(out, "atlas join") {
		t.Errorf("install --map should point at atlas join, exit %d:\n%s", code, out)
	}
}

func TestJoinRegistersADedicatedMapAtItsRepositoryRoot(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	dir, url := gitRepoWith(t, map[string]string{"workspace.yaml": wsYAML})
	if code, out := runJoin(t, home, url); code != 0 {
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
	os.WriteFile(filepath.Join(dir, "workspace.yaml"), []byte(profileYAML("git@github.com:acme/api.git", "https://github.com/acme/web.git", "git@github.com:acme/jobs.git")), 0o644)
	gitRun(t, dir, "commit", "-qam", "more")
	if code, out := runJoin(t, home, url); code != 0 {
		t.Fatal(out)
	}
	if reg := read(t, filepath.Join(home, ".atlas/workspaces.yaml")); !strings.Contains(reg, "acme/jobs.git") || strings.Count(reg, "name: maps") != 1 {
		t.Errorf("entry not refreshed in place:\n%s", reg)
	}
	if !strings.Contains(read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md")), "workspaces.yaml") {
		t.Error("join did not install the skill that looks the Workspace up in the list")
	}
}

func TestJoinRegistersAnInRepositoryMapHostedInAnotherRepository(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	url := gitRepoHostingMap(t)
	if code, out := runJoin(t, home, url); code != 0 {
		t.Fatal(out)
	}
	reg := read(t, filepath.Join(home, ".atlas/workspaces.yaml"))
	if !strings.Contains(reg, "name: maps") || !strings.Contains(reg, "path: .atlas") {
		t.Errorf("registry:\n%s", reg)
	}
	read(t, filepath.Join(home, ".atlas/maps/.atlas/workspace.yaml"))
}

func TestJoinLocalFolderIsUsedInPlace(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	dir := filepath.Join(t.TempDir(), "solo")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "workspace.yaml"), []byte(wsYAML), 0o644)
	if code, out := runJoin(t, home, dir); code != 0 {
		t.Fatal(out)
	}
	reg := read(t, filepath.Join(home, ".atlas/workspaces.yaml"))
	if !strings.Contains(reg, "name: solo") || !strings.Contains(reg, "home: "+dir) {
		t.Errorf("registry:\n%s", reg)
	}
	if _, err := os.Stat(filepath.Join(home, ".atlas/solo")); err == nil {
		t.Error("cloned a local folder")
	}
	// A relative folder is listed by its absolute path: an absolute home is what marks a local Map.
	t.Chdir(filepath.Dir(dir))
	if code, out := runJoin(t, home, "solo", "--name", "solo-again"); code != 0 {
		t.Fatal(out)
	}
	if e := workspaceList(t, home)["solo-again"]; e.Home != dir || e.Path != "." {
		t.Errorf("entry = %+v; want home %s", e, dir)
	}
}

func TestJoinRejectsAMapWithoutWorkspaceYaml(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	_, url := gitRepoWith(t, map[string]string{"README.md": "x"})
	if code, out := runJoin(t, home, url); code == 0 || !strings.Contains(out, ".atlas/workspace.yaml") {
		t.Errorf("should fail naming both places it looked:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(home, ".atlas/workspaces.yaml")); err == nil {
		t.Error("registered a Workspace that has no Map")
	}
}

func TestJoinRefusesAnInRepositoryMapWhoseHostIsNotACoreRepository(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	_, url := gitRepoWith(t, map[string]string{".atlas/workspace.yaml": wsYAML})
	if code, out := runJoin(t, home, url); code == 0 || !strings.Contains(out, "not a Core Repository") {
		t.Errorf("exit %d, want a refusal saying the host is not a Core Repository:\n%s", code, out)
	}
}

func TestJoinNameFlagNamesTheWorkspaceAndATakenNameIsRefused(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	url := gitRepoHostingMap(t)
	if code, out := runJoin(t, home, url, "--name", "teramigo"); code != 0 {
		t.Fatal(out)
	}
	if e := workspaceList(t, home)["teramigo"]; e.Home != url || e.Path != ".atlas" {
		t.Errorf("entry = %+v", e)
	}
	_, other := gitRepoWith(t, map[string]string{"workspace.yaml": wsYAML})
	if code, out := runJoin(t, home, other, "--name", "teramigo"); code == 0 || !strings.Contains(out, "--name") {
		t.Errorf("a name listed for another Map home should be refused with a --name hint:\n%s", out)
	}
}
