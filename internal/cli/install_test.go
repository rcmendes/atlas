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
	for _, want := range []string{"git@github.com:acme/map.git", "~/.atlas/work/", "Playbook 1: Discovery", "Playbook 2: Impact analysis", "see-through", "two hops", "Pins", "Playbook 3: Scope definition", "Unknowns"} {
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
	for _, args := range [][]string{{"--workspace", "work"}, {"--map", "nope", "--workspace", "work"}, {"--map", "https://h.com/m.git", "--workspace", "../x"}} {
		if code, _ := runInstall(t, home, args...); code == 0 {
			t.Errorf("%v should fail", args)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".claude/skills")); err == nil {
		t.Error("wrote despite invalid input")
	}
}
