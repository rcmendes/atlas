package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
)

// runCLI executes the CLI with explicit stdin and streams.
func runCLI(args []string, stdin string) (int, string, string) {
	var out, errb bytes.Buffer
	code := cli.RunIO(args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func mapInit(args ...string) (int, string, string) {
	return runCLI(withCommand("map init", args), "")
}

// withCommand puts the (possibly two-word) command after a leading -C <dir>, which Atlas reads
// only before the command, the way git does.
func withCommand(command string, args []string) []string {
	var pre []string
	if len(args) > 1 && args[0] == "-C" {
		pre, args = args[:2], args[2:]
	}
	return append(append(append([]string{}, pre...), strings.Fields(command)...), args...)
}

// bareRemote builds a bare repository standing in for the remote; no hosting service is involved.
func bareRemote(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "remote.git")
	git(t, t.TempDir(), "init", "-q", "--bare", dir)
	return dir
}

func wsFolder(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "work")
	write(t, filepath.Join(dir, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\n")
	return dir
}

func TestMapInitLocalCreatesGitRepositoryWithCommitAndStatesTradeOff(t *testing.T) {
	ws := wsFolder(t)
	code, out, errOut := mapInit("-C", ws, "--local")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if n := strings.Count(strings.TrimSpace(git(t, ws, "log", "--oneline")), "\n"); n != 0 {
		t.Fatalf("want exactly one commit, got %s", git(t, ws, "log", "--oneline"))
	}
	if files := git(t, ws, "ls-tree", "-r", "--name-only", "HEAD"); !strings.Contains(files, "workspace.yaml") {
		t.Errorf("initial commit lacks workspace.yaml: %s", files)
	}
	if r := git(t, ws, "remote"); r != "" {
		t.Errorf("local Map should have no remote, got %q", r)
	}
	for _, want := range []string{"sharing", "CI", "other machines", "atlas map init --remote"} {
		if !strings.Contains(out+errOut, want) {
			t.Errorf("output should state what is lost (%q):\n%s%s", want, out, errOut)
		}
	}
}

func TestMapInitRequiresExactlyOneMode(t *testing.T) {
	ws := wsFolder(t)
	if code, _, _ := mapInit("-C", ws); code == 0 {
		t.Error("no mode flag should fail")
	}
	if code, _, _ := mapInit("-C", ws, "--local", "--remote", "git@github.com:acme/map.git"); code == 0 {
		t.Error("--local with --remote should fail")
	}
	if code, _, _ := mapInit("-C", ws, "--github", "acme/map", "--remote", "git@github.com:acme/map.git"); code == 0 {
		t.Error("--github with --remote should fail")
	}
	if _, err := os.Stat(filepath.Join(ws, ".git")); err == nil {
		t.Error("a failed init should not create the repository")
	}
}

func TestMapInitRemoteNeverPublishesWithoutExplicitYes(t *testing.T) {
	remote := bareRemote(t)
	for _, stdin := range []string{"", "no\n", "y\n"} {
		ws := wsFolder(t)
		code, out, errOut := runCLI([]string{"-C", ws, "map", "init", "--remote", remote}, stdin)
		if code == 0 {
			t.Errorf("stdin %q: publish without yes should fail", stdin)
		}
		if !strings.Contains(out+errOut, "yes") {
			t.Errorf("stdin %q: the refusal should mention the required yes", stdin)
		}
	}
	if refs := git(t, filepath.Dir(remote), "-C", remote, "for-each-ref"); refs != "" {
		t.Errorf("nothing should have been pushed, got %q", refs)
	}
}

func TestMapInitRemoteWithYesPushesAndSetsOrigin(t *testing.T) {
	remote := bareRemote(t)
	ws := wsFolder(t)
	code, out, errOut := runCLI([]string{"-C", ws, "map", "init", "--remote", remote}, "yes\n")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if r := git(t, ws, "remote", "get-url", "origin"); r != remote {
		t.Errorf("origin = %q, want %q", r, remote)
	}
	local := git(t, ws, "rev-parse", "HEAD")
	pushed := git(t, filepath.Dir(remote), "-C", remote, "rev-parse", "main")
	if local != pushed {
		t.Errorf("remote main %s != local HEAD %s", pushed, local)
	}
	// --yes skips the prompt for scripts and CI.
	ws2 := wsFolder(t)
	remote2 := bareRemote(t)
	code, out, errOut = runCLI([]string{"-C", ws2, "map", "init", "--remote", remote2, "--yes"}, "")
	if code != 0 {
		t.Fatalf("--yes exit %d: %s %s", code, out, errOut)
	}
}

func TestMapInitGitHubCreatesRepositoryOnlyAfterYes(t *testing.T) {
	remote := bareRemote(t)
	var created []string
	defer cli.WithGitHubCreator(func(ownerName string) (string, error) {
		created = append(created, ownerName)
		return remote, nil
	})()
	ws := wsFolder(t)
	if code, _, _ := runCLI([]string{"-C", ws, "map", "init", "--github", "acme/map"}, "no\n"); code == 0 {
		t.Fatal("refusal should fail")
	}
	if len(created) != 0 {
		t.Fatalf("gh must not run without yes, ran %v", created)
	}
	ws2 := wsFolder(t)
	code, out, errOut := runCLI([]string{"-C", ws2, "map", "init", "--github", "acme/map"}, "yes\n")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if len(created) != 1 || created[0] != "acme/map" {
		t.Fatalf("gh repo create should run once for acme/map, got %v", created)
	}
	local := git(t, ws2, "rev-parse", "HEAD")
	pushed := git(t, filepath.Dir(remote), "-C", remote, "rev-parse", "main")
	if local != pushed {
		t.Errorf("remote main %s != local HEAD %s", pushed, local)
	}
	if code, _, _ := runCLI([]string{"-C", ws2, "map", "init", "--github", "bogus"}, "yes\n"); code == 0 {
		t.Error("owner/name without exactly one slash should fail")
	}
}

func TestMapInitRemoteOnExistingLocalMapPushesHistoryAndRepointsTheWorkspaceList(t *testing.T) {
	ws := wsFolder(t)
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	if code, out, errOut := mapInit("-C", ws, "--local"); code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	t.Setenv("HOME", home)
	write(t, filepath.Join(home, ".atlas", "workspaces.yaml"), "workspaces:\n  - name: work\n    home: "+ws+"\n    path: .\n    repositories: [git@github.com:acme/orders.git]\n")
	// A second commit exists only locally; the later push must carry the whole history.
	write(t, filepath.Join(ws, "INDEX.md"), "# Map\n")
	git(t, ws, "add", ".")
	git(t, ws, "commit", "-q", "-m", "scan output")
	remote := bareRemote(t)
	code, out, errOut := runCLI([]string{"-C", ws, "map", "init", "--remote", remote}, "yes\n")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if n := git(t, filepath.Dir(remote), "-C", remote, "rev-list", "--count", "main"); n != "2" {
		t.Errorf("remote should hold both commits, has %s", n)
	}
	if got := workspaceList(t, home)["work"].Home; got != "file://localhost"+remote {
		t.Errorf("Workspace list entry should now use the remote URL, has %q", got)
	}
	// Re-running init is idempotent: no extra commit, still one remote.
	code, out, errOut = runCLI([]string{"-C", ws, "map", "init", "--remote", remote}, "yes\n")
	if code != 0 {
		t.Fatalf("re-run exit %d: %s %s", code, out, errOut)
	}
	if n := git(t, ws, "rev-list", "--count", "HEAD"); n != "2" {
		t.Errorf("re-run should not commit, history has %s commits", n)
	}
}
