package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// monoRoot builds one git Repository with a scannable Cargo crate, standing in for a
// mono-repo product root.
func monoRoot(t *testing.T) string {
	t.Helper()
	parent := t.TempDir()
	root := filepath.Join(parent, "acme")
	initRepo(t, parent, "acme", "git@github.com:acme/acme.git")
	write(t, filepath.Join(root, "Cargo.toml"), "[package]\nname = \"acme-api\"\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-q", "-m", "init")
	return root
}

func TestSetupYesOnASingleRepositoryUsesTheInRepositoryMap(t *testing.T) {
	home := setupHome(t)
	root := monoRoot(t)
	commitsBefore := git(t, root, "rev-list", "--count", "HEAD")

	code, out, errOut := runCLI([]string{"setup", root, "--yes"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	ws := filepath.Join(root, ".atlas")
	for _, f := range []string{"workspace.yaml", "map.json"} {
		if _, err := os.Stat(filepath.Join(ws, f)); err != nil {
			t.Errorf("setup did not leave %s: %v", f, err)
		}
	}
	if strings.Contains(read(t, filepath.Join(ws, "workspace.yaml")), "acme/acme") == false {
		t.Error("workspace.yaml does not list the Repository")
	}
	// The dedicated Map home is for a folder of sibling clones, not a mono-repo.
	if _, err := os.Stat(filepath.Join(home, ".atlas", "acme")); err == nil {
		t.Error("setup wrote the dedicated Map home for a mono-repo root")
	}
	// The in-Repository Map is versioned by its Repository: no nested git repository,
	// and atlas never commits into the product Repository.
	if _, err := os.Stat(filepath.Join(ws, ".git")); err == nil {
		t.Error("the in-Repository Map became a nested git repository")
	}
	if got := git(t, root, "rev-list", "--count", "HEAD"); got != commitsBefore {
		t.Errorf("setup committed into the product Repository: %s commits before, %s after", commitsBefore, got)
	}
	// The installed skill is the Workspace-agnostic one that finds .atlas from the checkout.
	skill := read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md"))
	if !strings.Contains(skill, "git rev-parse --show-toplevel") {
		t.Error("skill is not the Workspace-agnostic in-Repository one")
	}
	if strings.Contains(skill, "~/.atlas/acme/acme") {
		t.Error("skill is wired to a dedicated Workspace folder")
	}
}

func TestSetupInRepositoryRerunIsIdempotent(t *testing.T) {
	setupHome(t)
	root := monoRoot(t)

	for i, label := range []string{"first run", "re-run"} {
		code, out, errOut := runCLI([]string{"setup", root, "--yes"}, "")
		if code != 0 {
			t.Fatalf("%s, exit %d: %s %s", label, code, out, errOut)
		}
		if i == 1 && !strings.Contains(out, "already up to date") {
			t.Errorf("re-run should find workspace.yaml unchanged:\n%s", out)
		}
	}
	ws := filepath.Join(root, ".atlas")
	if _, err := os.Stat(filepath.Join(ws, ".git")); err == nil {
		t.Error("re-run turned the in-Repository Map into a nested git repository")
	}
	if n := strings.Count(git(t, root, "log", "--oneline"), "\n") + 1; n != 1 {
		t.Errorf("the product Repository gained commits: %d", n)
	}
}

func TestSetupInRepositoryInteractiveAsksAndDeclineWritesNothing(t *testing.T) {
	setupHome(t)
	root := monoRoot(t)

	code, out, _ := runCLI([]string{"setup", root}, "\n")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	plan, _, _ := strings.Cut(out, "Proceed? [Y/n]")
	if plan == out || !strings.Contains(plan, filepath.Join(root, ".atlas")) || !strings.Contains(plan, "Skill: Claude Code") {
		t.Errorf("interactive run did not show the plan and ask once before writing:\n%s", out)
	}
	if strings.Count(out, "?") != 1 || strings.Contains(out, "atlas publish") {
		t.Errorf("an in-Repository Map has one question and nothing to publish:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(root, ".atlas", "map.json")); err != nil {
		t.Error(err)
	}

	root2 := monoRoot(t)
	if code, _, _ := runCLI([]string{"setup", root2}, "n\n"); code == 0 {
		t.Error("declining should fail")
	}
	if _, err := os.Stat(filepath.Join(root2, ".atlas")); err == nil {
		t.Error("declined setup wrote files")
	}
}

func TestSetupMapAndLocalFlagsPointAtPublish(t *testing.T) {
	home := setupHome(t)
	for _, root := range []string{monoRoot(t), setupRoot(t)} {
		for _, args := range [][]string{{"--map", "https://example.com/acme/map.git"}, {"--local"}, {"--map=x"}} {
			code, out, errOut := runCLI(append([]string{"setup", root, "--yes"}, args...), "")
			if code == 0 || !strings.Contains(errOut, "atlas publish") || out != "" {
				t.Errorf("%v: want a one-line pointer at atlas publish, got exit %d: %s %s", args, code, out, errOut)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".atlas")); err == nil {
		t.Error("a refused setup wrote files")
	}
}
