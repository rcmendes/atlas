package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apoema/atlas/internal/cli"
)

func runInstall(t *testing.T, home string, args ...string) (int, string) {
	t.Helper()
	t.Setenv("HOME", home)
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
	for _, want := range []string{"git rev-parse --show-toplevel", ".atlas/workspace.yaml", "Never pull or clone", "no Atlas Map was found", "Last scanned SHA", "Playbook 3: Scope definition"} {
		if !strings.Contains(skill, want) {
			t.Errorf("skill lacks %q", want)
		}
	}
	for _, bad := range []string{"{{", "- Workspace: `", "git clone", "~/.atlas/"} {
		if strings.Contains(skill, bad) {
			t.Errorf("agnostic skill contains %q", bad)
		}
	}
	cmd := read(t, filepath.Join(home, ".claude/commands/atlas-enrich.md"))
	if !strings.Contains(cmd, ".atlas/workspace.yaml") || !strings.Contains(cmd, "atlas enrich pending") || strings.Contains(cmd, "{{") {
		t.Error(cmd)
	}
	for _, want := range []string{"symbolic-ref", "status --porcelain", "refuse", "add .atlas", "push"} {
		if !strings.Contains(cmd, want) {
			t.Errorf("in-Repository /atlas-enrich lacks %q", want)
		}
	}
	read(t, filepath.Join(home, ".agents/skills/atlas-enrich/SKILL.md"))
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
