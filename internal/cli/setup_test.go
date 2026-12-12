package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setupRoot builds a folder of two sibling clones, each with a scannable Cargo crate.
func setupRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "acme")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"orders", "billing"} {
		repo := initRepo(t, root, n, "git@github.com:acme/"+n+".git")
		write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \""+n+"-api\"\n")
		git(t, repo, "add", ".")
		git(t, repo, "commit", "-q", "-m", "init")
	}
	return root
}

func setupHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ANTHROPIC_API_KEY", "") // the suggested next step must not depend on the developer's shell
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestSetupYesLeavesAScannedLocalMapAndAnInstalledSkill(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)

	code, out, errOut := runCLI([]string{"setup", root, "--yes"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	ws := filepath.Join(home, ".atlas", "acme")
	for _, f := range []string{"workspace.yaml", "map.json", ".git"} {
		if _, err := os.Stat(filepath.Join(ws, f)); err != nil {
			t.Errorf("setup did not leave %s: %v", f, err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".claude/skills/atlas/SKILL.md")); err != nil {
		t.Error("skill not installed:", err)
	}
	if e := workspaceList(t, home)["acme"]; e.Home != ws || e.Root != root {
		t.Errorf("Workspace list entry = %+v; want home %s and root %s", e, ws, root)
	}
	for _, want := range []string{"orders", "billing", "Units found", "wrote", "/atlas-enrich", "Units lack a Unit profile."} {
		if !strings.Contains(out, want) {
			t.Errorf("summary lacks %q:\n%s", want, out)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(out), "atlas publish acme <url>   (or --github <owner>/<name> to create a private repository)") {
		t.Errorf("setup should end with the atlas publish command:\n%s", out)
	}
}

func TestSetupWithoutAnyHarnessKeepsWorkspaceAndExitsZeroWithNextStep(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := setupRoot(t)

	code, out, errOut := runCLI([]string{"setup", root, "--yes"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(home, ".atlas", "acme", "map.json")); err != nil {
		t.Errorf("Map not written: %v", err)
	}
	if !strings.Contains(out, "atlas install --harness") {
		t.Errorf("output should name the next step:\n%s", out)
	}
}
