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

// addOrigin gives the clone at dir the origin git@github.com:acme/<folder>.git, the remote fixtures list in
// workspace.yaml, as a scan matches Core Repositories to clones by origin.
func addOrigin(t *testing.T, dir string) {
	t.Helper()
	summaryGit(t, dir, "remote", "add", "origin", "git@github.com:acme/"+filepath.Base(dir)+".git")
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
	addOrigin(t, repo)
	summaryWrite(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	summaryWrite(t, filepath.Join(repo, "src/lib.rs"), "")
	summaryGit(t, repo, "add", ".")
	summaryGit(t, repo, "commit", "-q", "-m", "init")
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git"))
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
	addOrigin(t, repo)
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
	summaryClone(t, root, "hidden", map[string]string{"hidden/package.json": `{"name":"hidden"}`, ".atlas.yaml": "units: []\n"})
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git", "git@github.com:acme/empty.git", "git@github.com:acme/hidden.git")+"exclude:\n  - hidden\n")
	var stderr bytes.Buffer
	code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr)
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

func TestScanSummaryStaysOutOfPipedStderr(t *testing.T) {
	root, ws := summaryFixture(t)
	var stderr bytes.Buffer
	code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr)
	if code != 0 {
		t.Fatal(code, stderr.String())
	}
	out := stderr.String()
	if strings.Contains(out, "Units found") || strings.Contains(out, "Next step:") {
		t.Fatalf("human summary leaked into non-terminal stderr:\n%s", out)
	}
	if !strings.Contains(out, `msg="scan completed"`) {
		t.Fatalf("structured scan log missing:\n%s", out)
	}
}

func TestScanPrintsSummaryAndNextStepOnTerminal(t *testing.T) {
	withTerminalStderr(t)
	t.Setenv("ANTHROPIC_API_KEY", "")
	root, ws := summaryFixture(t)
	var stderr bytes.Buffer
	code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr)
	if code != 0 {
		t.Fatal(code, stderr.String())
	}
	out := stderr.String()
	for _, want := range []string{
		"Repository", "Units found", "Components", "Warnings",
		"acme/orders", "1",
		"Next step:", "/atlas-enrich", "1 Unit lacks a Unit profile",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("summary lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "run `atlas enrich`") {
		t.Errorf("with no API key the next step is Agent mode only:\n%s", out)
	}
}

func TestScanNextStepIsAPIModeWhenTheKeyIsSet(t *testing.T) {
	withTerminalStderr(t)
	t.Setenv("ANTHROPIC_API_KEY", "k")
	root, ws := summaryFixture(t)
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	if out := stderr.String(); !strings.Contains(out, "Next step: run `atlas enrich`") || strings.Contains(out, "/atlas-enrich") {
		t.Errorf("with ANTHROPIC_API_KEY set the next step is API mode:\n%s", out)
	}
}

func TestScanSummaryIncludesMissingCloneOnFailure(t *testing.T) {
	withTerminalStderr(t)
	root, ws := summaryFixture(t)
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git", "git@github.com:acme/ghost.git"))
	var stderr bytes.Buffer
	code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr)
	if code != 1 {
		t.Fatal(code, stderr.String())
	}
	out := stderr.String()
	line := ""
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "acme/ghost") {
			line = l
		}
	}
	fields := strings.Fields(line)
	if len(fields) < 4 || fields[1] != "0" || fields[2] != "0" || !strings.Contains(line, "zero Units: not cloned") {
		t.Fatalf("acme/ghost row = %q, want zero counts and not cloned in:\n%s", line, out)
	}
	failureAt := strings.Index(out, "repositories could not be opened")
	tableAt := strings.Index(out, "Repository\t")
	if tableAt < 0 {
		tableAt = strings.Index(out, "Repository")
	}
	if failureAt < 0 || tableAt < failureAt {
		t.Fatalf("summary table is not after the failure line (failure at %d, table at %d):\n%s", failureAt, tableAt, out)
	}
}

func TestScanSummaryCountsOnlyUnitsStillMissingAProfile(t *testing.T) {
	withTerminalStderr(t)
	root, ws := summaryFixture(t)
	var first bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &first); code != 0 {
		t.Fatal(code, first.String())
	}
	profile := `{"purpose":"Stores orders","capabilities":["Place orders"],"concepts":["Order"],"owningTeam":"team-sales","stack":["Rust"],"components":{}}`
	var applyErr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "enrich", "apply", "acme/orders"}, strings.NewReader(profile), io.Discard, &applyErr); code != 0 {
		t.Fatal(code, applyErr.String())
	}
	var second bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &second); code != 0 {
		t.Fatal(code, second.String())
	}
	if !strings.Contains(second.String(), "0 Units lack a Unit profile") || strings.Contains(second.String(), "1 Unit lacks a Unit profile") {
		t.Fatalf("profile count did not clear after a scan:\n%s", second.String())
	}
}
