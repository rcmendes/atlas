package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
	"github.com/rcmendes/atlas/internal/maprepo"
)

// runCLI executes the CLI with explicit stdin and streams.
func runCLI(args []string, stdin string) (int, string, string) {
	var out, errb bytes.Buffer
	code := cli.RunIO(args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

// publishIn runs atlas publish with the Map folder ws as the current folder.
func publishIn(ws, stdin string, args ...string) (int, string, string) {
	return runCLI(append([]string{"-C", ws, "publish"}, args...), stdin)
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
	write(t, filepath.Join(dir, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n")
	return dir
}

func TestPublishNeedsExactlyOneRemote(t *testing.T) {
	ws := wsFolder(t)
	if code, _, _ := publishIn(ws, "yes\n"); code == 0 {
		t.Error("no remote should fail")
	}
	if code, _, _ := publishIn(ws, "yes\n", "git@github.com:acme/map.git", "--github", "acme/map"); code == 0 {
		t.Error("a URL with --github should fail")
	}
	if code, _, _ := publishIn(ws, "yes\n", "work", "git@github.com:acme/map.git", "extra"); code == 0 {
		t.Error("a third positional should fail")
	}
	if _, err := os.Stat(filepath.Join(ws, ".git")); err == nil {
		t.Error("a failed publish should not create the repository")
	}
}

func TestPublishRefusesAnInRepositoryMapBeforeAskingOrCreatingAnything(t *testing.T) {
	repo := initRepo(t, t.TempDir(), "orders", "git@github.com:acme/orders.git")
	write(t, filepath.Join(repo, ".atlas", "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n")
	var created []string
	defer cli.WithGitHubCreator(func(n string) (string, error) { created = append(created, n); return "", nil })()

	code, out, errOut := runCLI([]string{"-C", repo, "publish", "--github", "acme/orders-map"}, "yes\n")
	if code == 0 || !strings.Contains(errOut, "In-Repository Map") || strings.Contains(out, "Type yes") || len(created) != 0 {
		t.Fatalf("exit %d, created %v: %s %s", code, created, out, errOut)
	}
	if r := git(t, repo, "remote", "get-url", "origin"); r != "git@github.com:acme/orders.git" {
		t.Errorf("the host Repository's origin changed to %q", r)
	}
}

func TestPublishRefusesAMapThatAlreadyPublishesElsewhere(t *testing.T) {
	ws := wsFolder(t)
	first := bareRemote(t)
	if code, out, errOut := publishIn(ws, "", first, "--yes"); code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	var created []string
	defer cli.WithGitHubCreator(func(n string) (string, error) { created = append(created, n); return "", nil })()
	for _, args := range [][]string{{bareRemote(t)}, {"--github", "acme/map"}} {
		code, out, errOut := publishIn(ws, "yes\n", args...)
		if code == 0 || !strings.Contains(errOut, "already publishes to "+first) || strings.Contains(out, "Type yes") {
			t.Errorf("%v: exit %d: %s %s", args, code, out, errOut)
		}
	}
	if len(created) != 0 {
		t.Errorf("gh repo create ran for a Map that already publishes: %v", created)
	}
}

func TestPublishTakesTheWorkspaceByNameWithFlagsAnywhere(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ws := wsFolder(t)
	write(t, filepath.Join(home, ".atlas", "workspaces.yaml"), "workspaces:\n  - name: work\n    home: "+ws+"\n    path: .\n    repositories: [git@github.com:acme/orders.git]\n")
	remote := bareRemote(t)
	code, out, errOut := runCLI([]string{"publish", "--yes", "work", remote}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if r := git(t, ws, "remote", "get-url", "origin"); r != remote {
		t.Errorf("origin = %q, want %q", r, remote)
	}
	if got := workspaceList(t, home)["work"].Home; got != "file://localhost"+remote {
		t.Errorf("Workspace list entry should now use the remote URL, has %q", got)
	}
}

func TestPublishRemoteNeverPublishesWithoutExplicitYes(t *testing.T) {
	remote := bareRemote(t)
	for _, stdin := range []string{"", "no\n", "y\n"} {
		ws := wsFolder(t)
		code, out, errOut := publishIn(ws, stdin, remote)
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

func TestPublishRemoteWithYesPushesAndSetsOrigin(t *testing.T) {
	remote := bareRemote(t)
	ws := wsFolder(t)
	code, out, errOut := publishIn(ws, "yes\n", remote)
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
	code, out, errOut = publishIn(ws2, "", remote2, "--yes")
	if code != 0 {
		t.Fatalf("--yes exit %d: %s %s", code, out, errOut)
	}
}

func TestPublishGitHubCreatesRepositoryOnlyAfterYes(t *testing.T) {
	remote := bareRemote(t)
	var created []string
	defer cli.WithGitHubCreator(func(ownerName string) (string, error) {
		created = append(created, ownerName)
		return remote, nil
	})()
	ws := wsFolder(t)
	if code, _, _ := publishIn(ws, "no\n", "--github", "acme/map"); code == 0 {
		t.Fatal("refusal should fail")
	}
	if len(created) != 0 {
		t.Fatalf("gh must not run without yes, ran %v", created)
	}
	ws2 := wsFolder(t)
	code, out, errOut := publishIn(ws2, "yes\n", "--github", "acme/map")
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
	if code, _, _ := publishIn(wsFolder(t), "yes\n", "--github", "bogus"); code == 0 {
		t.Error("owner/name without exactly one slash should fail")
	}
}

func TestPublishRemoteOnExistingLocalMapPushesHistoryAndRepointsTheWorkspaceList(t *testing.T) {
	ws := wsFolder(t)
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	if _, err := maprepo.EnsureRepo(ws); err != nil { // the local-only Map setup leaves
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	write(t, filepath.Join(home, ".atlas", "workspaces.yaml"), "workspaces:\n  - name: work\n    home: "+ws+"\n    path: .\n    repositories: [git@github.com:acme/orders.git]\n")
	// A second commit exists only locally; the later push must carry the whole history.
	write(t, filepath.Join(ws, "INDEX.md"), "# Map\n")
	git(t, ws, "add", ".")
	git(t, ws, "commit", "-q", "-m", "scan output")
	remote := bareRemote(t)
	code, out, errOut := publishIn(ws, "yes\n", remote)
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if n := git(t, filepath.Dir(remote), "-C", remote, "rev-list", "--count", "main"); n != "2" {
		t.Errorf("remote should hold both commits, has %s", n)
	}
	if got := workspaceList(t, home)["work"].Home; got != "file://localhost"+remote {
		t.Errorf("Workspace list entry should now use the remote URL, has %q", got)
	}
	// Re-running publish is idempotent: no extra commit, still one remote.
	code, out, errOut = publishIn(ws, "yes\n", remote)
	if code != 0 {
		t.Fatalf("re-run exit %d: %s %s", code, out, errOut)
	}
	if n := git(t, ws, "rev-list", "--count", "HEAD"); n != "2" {
		t.Errorf("re-run should not commit, history has %s commits", n)
	}
}
