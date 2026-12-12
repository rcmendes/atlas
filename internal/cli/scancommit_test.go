package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/maprepo"
)

func scanCommitCLI(root, ws string, extra ...string) (int, string, string) {
	args := append([]string{"-C", ws, "scan", "--root", root}, extra...)
	return runCLI(args, "")
}

func TestScanCommitRequiresAGitRepository(t *testing.T) {
	root, ws, _ := fixture(t)
	code, _, errOut := scanCommitCLI(root, ws, "--commit")
	if code == 0 {
		t.Fatal("--commit outside a git repository should fail")
	}
	if !strings.Contains(errOut, "atlas setup") {
		t.Errorf("the error should point at atlas setup:\n%s", errOut)
	}
}

func TestScanCommitCommitsTheMapOutput(t *testing.T) {
	root, ws, _ := fixture(t)
	if _, err := maprepo.EnsureRepo(ws); err != nil { // the local-only Map setup leaves
		t.Fatal(err)
	}
	before := git(t, ws, "rev-list", "--count", "HEAD")
	code, _, errOut := scanCommitCLI(root, ws, "--commit")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if n := git(t, ws, "rev-list", "--count", "HEAD"); n == before {
		t.Error("scan --commit should commit the new Map files")
	}
	files := git(t, ws, "show", "--name-only", "--format=", "HEAD")
	for _, want := range []string{"map.json", "INDEX.md"} {
		if !strings.Contains(files, want) {
			t.Errorf("scan commit lacks %s:\n%s", want, files)
		}
	}
	// A second scan with no changes commits nothing but still succeeds.
	head := git(t, ws, "rev-parse", "HEAD")
	code, _, errOut = scanCommitCLI(root, ws, "--commit")
	if code != 0 {
		t.Fatalf("unchanged scan exit %d: %s", code, errOut)
	}
	if h := git(t, ws, "rev-parse", "HEAD"); h != head {
		t.Error("unchanged scan output should not produce a commit")
	}
	// Scan output stays reviewable history: the local Map is one commit per refresh.
	write(t, filepath.Join(root, "orders", "src", "more.rs"), "")
	git(t, filepath.Join(root, "orders"), "add", ".")
	git(t, filepath.Join(root, "orders"), "commit", "-q", "-m", "more")
	if code, _, errOut := scanCommitCLI(root, ws, "--commit"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if n := git(t, ws, "rev-list", "--count", "HEAD"); n != "3" {
		t.Errorf("want 3 commits (init + 2 refreshes), got %s", n)
	}
	if _, err := os.Stat(filepath.Join(ws, ".git")); err != nil {
		t.Error("the local Map should stay a git repository")
	}
}
