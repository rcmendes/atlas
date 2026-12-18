package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupRerunUpdatesInPlaceAndKeepsTheRemoteMap(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	bare := bareRemote(t)
	// install only accepts URL-shaped remotes, so git redirects this one to the bare repository.
	remote := "https://example.com/acme/map.git"
	write(t, filepath.Join(home, ".gitconfig"), "[url \""+bare+"\"]\n\tinsteadOf = "+remote+"\n")

	if code, out, errOut := runCLI([]string{"setup", root, "--yes"}, ""); code != 0 {
		t.Fatalf("first run, exit %d: %s %s", code, out, errOut)
	}
	if code, out, errOut := runCLI([]string{"publish", "acme", remote, "--yes"}, ""); code != 0 {
		t.Fatalf("publish, exit %d: %s %s", code, out, errOut)
	}
	// A new clone appears; the re-run must push the refreshed Map to the same remote.
	repo := initRepo(t, root, "shipping", "git@github.com:acme/shipping.git")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"shipping-api\"\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")

	code, out, errOut := runCLI([]string{"setup", root, "--yes"}, "")
	if code != 0 {
		t.Fatalf("re-run, exit %d: %s %s", code, out, errOut)
	}
	ws := filepath.Join(home, ".atlas", "acme")
	if !strings.Contains(read(t, filepath.Join(ws, "workspace.yaml")), "shipping") {
		t.Error("re-run did not update workspace.yaml")
	}
	if got, want := git(t, ws, "rev-parse", "HEAD"), git(t, bare, "rev-parse", "refs/heads/main"); got != want {
		t.Errorf("remote Map is behind the local one: %s vs %s", want, got)
	}
	if got := workspaceList(t, home)["acme"].Home; got != remote {
		t.Errorf("Workspace list entry lost the Map remote on re-run: %q", got)
	}
	if n := strings.Count(git(t, ws, "log", "--oneline"), "\n") + 1; n != 2 {
		t.Errorf("want 2 commits (initial + refresh), got %d", n)
	}
	if !strings.Contains(out, "published to "+remote) || strings.Contains(out, "atlas publish acme") {
		t.Errorf("the plan should name the remote, not suggest publishing again:\n%s", out)
	}
}

func TestSetupRerunKeepsHandEditsAndOnlyAddsNewClones(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	if code, out, errOut := runCLI([]string{"setup", root, "--yes"}, ""); code != 0 {
		t.Fatalf("first run, exit %d: %s %s", code, out, errOut)
	}
	ws := filepath.Join(home, ".atlas", "acme")
	file := filepath.Join(ws, "workspace.yaml")
	// Hand edits: a comment inside the list and an exclude.
	edited := strings.Replace(read(t, file), "      - url: git@github.com:acme/orders.git\n",
		"      - url: git@github.com:acme/orders.git\n      # kept by hand\n", 1) + "exclude:\n  - vendor\n"
	write(t, file, edited)
	repo := initRepo(t, root, "shipping", "git@github.com:acme/shipping.git")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"shipping-api\"\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")

	if code, out, errOut := runCLI([]string{"setup", root, "--yes"}, ""); code != 0 {
		t.Fatalf("re-run, exit %d: %s %s", code, out, errOut)
	}
	got := read(t, file)
	// The new clone is the only change: removing its line gives back the hand-edited file byte for byte.
	added := "      - url: git@github.com:acme/shipping.git\n"
	if !strings.Contains(got, added) || strings.Replace(got, added, "", 1) != edited {
		t.Errorf("re-run should only add the new clone; got:\n%s", got)
	}
	if !strings.Contains(read(t, filepath.Join(ws, "map.json")), "acme/shipping") {
		t.Error("re-run did not scan the new clone")
	}
}

func TestSetupRerunKeepsAndFlagsARepositoryWithNoClone(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	if code, out, errOut := runCLI([]string{"setup", root, "--yes"}, ""); code != 0 {
		t.Fatalf("first run, exit %d: %s %s", code, out, errOut)
	}
	file := filepath.Join(home, ".atlas", "acme", "workspace.yaml")
	edited := strings.Replace(read(t, file), "    core:\n", "    core:\n      - url: git@github.com:acme/legacy.git\n", 1)
	write(t, file, edited)

	// The scan still refuses a Map with a missing clone; workspace.yaml must survive that unchanged.
	code, out, errOut := runCLI([]string{"setup", root, "--yes"}, "")
	if code == 0 || !strings.Contains(errOut, "could not be opened") {
		t.Fatalf("re-run should stop at the scan for the missing clone, exit %d: %s %s", code, out, errOut)
	}
	if got := read(t, file); got != edited {
		t.Errorf("re-run changed workspace.yaml:\n%s", got)
	}
	if !strings.Contains(out, "acme/legacy: no clone found") {
		t.Errorf("re-run should flag the Repository with no clone:\n%s", out)
	}
}

func TestSetupInRepositoryRerunKeepsHandEdits(t *testing.T) {
	setupHome(t)
	root := monoRoot(t)
	if code, out, errOut := runCLI([]string{"setup", root, "--yes"}, ""); code != 0 {
		t.Fatalf("first run, exit %d: %s %s", code, out, errOut)
	}
	file := filepath.Join(root, ".atlas", "workspace.yaml")
	edited := read(t, file) + "exclude:\n  - vendor\n"
	write(t, file, edited)
	if code, out, errOut := runCLI([]string{"setup", root, "--yes"}, ""); code != 0 {
		t.Fatalf("re-run, exit %d: %s %s", code, out, errOut)
	}
	if got := read(t, file); got != edited {
		t.Errorf("re-run changed a hand-edited workspace.yaml:\n%s", got)
	}
}

func TestSetupEnterAtTheOneQuestionProceeds(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)

	code, out, errOut := runCLI([]string{"setup", root}, "\n")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	plan, _, _ := strings.Cut(out, "Proceed? [Y/n]")
	for _, want := range []string{"Repositories: 2 under", "orders", "Skill: Claude Code", "Map: " + filepath.Join(home, ".atlas", "acme") + ", a local git repository"} {
		if !strings.Contains(plan, want) {
			t.Errorf("the plan lacks %q:\n%s", want, out)
		}
	}
	if strings.Count(out, "?") != 1 {
		t.Errorf("setup should ask exactly one question:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(home, ".atlas", "acme", "map.json")); err != nil {
		t.Error(err)
	}
}

func TestSetupDeclinedConfirmationWritesNothing(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	if code, _, _ := runCLI([]string{"setup", root}, "n\n"); code == 0 {
		t.Error("declining should fail")
	}
	if _, err := os.Stat(filepath.Join(home, ".atlas")); err == nil {
		t.Error("declined setup wrote files")
	}
}
