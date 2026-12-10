package cli

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func summaryGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func summaryWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func summaryFixture(t *testing.T) (root, ws string) {
	root, ws = t.TempDir(), t.TempDir()
	repo := filepath.Join(root, "orders")
	summaryGit(t, root, "init", "-q", "-b", "main", repo)
	summaryWrite(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	summaryWrite(t, filepath.Join(repo, "src/lib.rs"), "")
	summaryGit(t, repo, "add", ".")
	summaryGit(t, repo, "commit", "-q", "-m", "init")
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\n")
	return root, ws
}

func withTerminalStderr(t *testing.T) {
	t.Helper()
	old := stderrIsTerminal
	stderrIsTerminal = func(io.Writer) bool { return true }
	t.Cleanup(func() { stderrIsTerminal = old })
}

func summaryClone(t *testing.T, root, folder string, files map[string]string) {
	t.Helper()
	repo := filepath.Join(root, folder)
	summaryGit(t, root, "init", "-q", "-b", "main", repo)
	for path, content := range files {
		summaryWrite(t, filepath.Join(repo, path), content)
	}
	summaryGit(t, repo, "add", ".")
	summaryGit(t, repo, "commit", "-q", "-m", "init")
}

func TestScanSummaryExplainsZeroUnitRepositories(t *testing.T) {
	withTerminalStderr(t)
	root, ws := summaryFixture(t)
	summaryClone(t, root, "empty", map[string]string{"README.md": "empty\n"})
	summaryClone(t, root, "hidden", map[string]string{"hidden/package.json": `{"name":"hidden"}`})
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\n  - git@github.com:acme/empty.git\n  - git@github.com:acme/hidden.git\nexclude:\n  - hidden\n")
	var stderr bytes.Buffer
	code := RunIO([]string{"scan", "--root", root, "--workspace", ws}, strings.NewReader(""), io.Discard, &stderr)
	if code != 0 {
		t.Fatal(code, stderr.String())
	}
	out := stderr.String()
	for repo, reason := range map[string]string{
		"acme/empty":  "zero Units: no recognised manifest",
		"acme/hidden": "zero Units: excluded path",
	} {
		line := ""
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, repo) {
				line = l
			}
		}
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[1] != "0" || fields[2] != "0" || !strings.Contains(line, reason) {
			t.Errorf("%s row = %q, want zero counts and %q in:\n%s", repo, line, reason, out)
		}
	}
}

func TestScanPrintsSummaryAndNextStepOnTerminal(t *testing.T) {
	withTerminalStderr(t)
	root, ws := summaryFixture(t)
	var stderr bytes.Buffer
	code := RunIO([]string{"scan", "--root", root, "--workspace", ws}, strings.NewReader(""), io.Discard, &stderr)
	if code != 0 {
		t.Fatal(code, stderr.String())
	}
	out := stderr.String()
	for _, want := range []string{
		"Repository", "Units found", "Components", "Warnings",
		"acme/orders", "1",
		"Next step:", "/atlas-enrich", "atlas enrich run", "1 Unit lacks a Unit profile",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("summary lacks %q:\n%s", want, out)
		}
	}
}
