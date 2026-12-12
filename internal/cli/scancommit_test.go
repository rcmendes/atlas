package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/maprepo"
)

func scanCLI(root, ws string, extra ...string) (int, string, string) {
	args := append([]string{"-C", ws, "scan", "--root", root}, extra...)
	return runCLI(args, "")
}

func TestScanCommitFlagPointsAtTheNewBehaviour(t *testing.T) {
	root, ws, _ := fixture(t)
	code, _, errOut := scanCLI(root, ws, "--commit")
	if code == 0 || !strings.Contains(errOut, "commits by itself in a dedicated Map repository") {
		t.Fatalf("exit %d, want the --commit pointer:\n%s", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(ws, "map.json")); err == nil {
		t.Error("a refused scan should write nothing")
	}
}

func TestScanInAPlainFolderWritesTheMapWithoutGit(t *testing.T) {
	root, ws, _ := fixture(t)
	if code, out, errOut := scanCLI(root, ws); code != 0 || strings.Contains(out, "committed") {
		t.Fatalf("exit %d, out %q: %s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(ws, ".git")); err == nil {
		t.Error("scan should not turn a plain folder into a git repository")
	}
}

func TestScanCommitsItsOutputInADedicatedMapRepository(t *testing.T) {
	root, ws, _ := fixture(t)
	if _, err := maprepo.EnsureRepo(ws); err != nil { // what atlas setup leaves
		t.Fatal(err)
	}
	code, out, errOut := scanCLI(root, ws)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.Contains(out, `committed "atlas scan: refresh the Map"`) {
		t.Errorf("scan should say it committed:\n%s", out)
	}
	files := git(t, ws, "show", "--name-only", "--format=", "HEAD")
	for _, want := range []string{"map.json", "INDEX.md"} {
		if !strings.Contains(files, want) {
			t.Errorf("scan commit lacks %s:\n%s", want, files)
		}
	}
	// A second scan with no changes commits nothing but still succeeds.
	head := git(t, ws, "rev-parse", "HEAD")
	if code, out, errOut := scanCLI(root, ws); code != 0 || strings.Contains(out, "committed") {
		t.Fatalf("unchanged scan: exit %d, out %q: %s", code, out, errOut)
	}
	if h := git(t, ws, "rev-parse", "HEAD"); h != head {
		t.Error("unchanged scan output should not produce a commit")
	}
	// Every refresh is one reviewable commit.
	write(t, filepath.Join(root, "orders", "src", "more.rs"), "")
	git(t, filepath.Join(root, "orders"), "add", ".")
	git(t, filepath.Join(root, "orders"), "commit", "-q", "-m", "more")
	if code, _, errOut := scanCLI(root, ws); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if n := git(t, ws, "rev-list", "--count", "HEAD"); n != "3" {
		t.Errorf("want 3 commits (init + 2 refreshes), got %s", n)
	}
	if st := git(t, ws, "status", "--porcelain"); st != "" {
		t.Errorf("scan should leave a clean Map repository:\n%s", st)
	}
}

// A Map folder inside a repository Atlas does not own — an In-Repository Map's host, or a
// dotfiles home holding ~/.atlas — is scanned but never committed into.
func TestScanNeverCommitsIntoAnEnclosingRepository(t *testing.T) {
	for name, sub := range map[string]string{"in-repository": ".atlas", "nested": "maps/acme"} {
		t.Run(name, func(t *testing.T) {
			root, src, _ := fixture(t)
			host := t.TempDir()
			git(t, host, "init", "-q", "-b", "main")
			write(t, filepath.Join(host, "README.md"), "host\n")
			git(t, host, "add", ".")
			git(t, host, "commit", "-q", "-m", "host")
			head := git(t, host, "rev-parse", "HEAD")
			ws := filepath.Join(host, sub)
			raw, _ := os.ReadFile(filepath.Join(src, "workspace.yaml"))
			write(t, filepath.Join(ws, "workspace.yaml"), string(raw))

			code, out, errOut := scanCLI(root, ws)
			if code != 0 || strings.Contains(out, "committed") {
				t.Fatalf("exit %d, out %q: %s", code, out, errOut)
			}
			if _, err := os.Stat(filepath.Join(ws, "map.json")); err != nil {
				t.Error("the Map should still be written")
			}
			if h := git(t, host, "rev-parse", "HEAD"); h != head {
				t.Error("scan committed into the enclosing repository")
			}
			if staged := git(t, host, "diff", "--cached", "--name-only"); staged != "" {
				t.Errorf("scan staged files in the enclosing repository:\n%s", staged)
			}
		})
	}
}
