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

	if code, out, errOut := runCLI([]string{"setup", root, "--yes", "--map", remote}, ""); code != 0 {
		t.Fatalf("first run, exit %d: %s %s", code, out, errOut)
	}
	// A new clone appears; the second run passes no --map and must still publish to the same remote.
	repo := initRepo(t, root, "shipping", "git@github.com:acme/shipping.git")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"shipping-api\"\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")

	code, out, errOut := runCLI([]string{"setup", root, "--yes"}, "")
	if code != 0 {
		t.Fatalf("re-run, exit %d: %s %s", code, out, errOut)
	}
	ws := filepath.Join(home, ".atlas", "acme", "acme")
	if !strings.Contains(read(t, filepath.Join(ws, "workspace.yaml")), "shipping") {
		t.Error("re-run did not update workspace.yaml")
	}
	if got, want := git(t, ws, "rev-parse", "HEAD"), git(t, bare, "rev-parse", "refs/heads/main"); got != want {
		t.Errorf("remote Map is behind the local one: %s vs %s", want, got)
	}
	if !strings.Contains(read(t, filepath.Join(home, ".claude/skills/atlas/SKILL.md")), remote) {
		t.Error("skill lost the Map remote on re-run")
	}
	if n := strings.Count(git(t, ws, "log", "--oneline"), "\n") + 1; n != 2 {
		t.Errorf("want 2 commits (initial + refresh), got %d", n)
	}
}

func TestSetupRerunKeepsHandEditsAndOnlyAddsNewClones(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	if code, out, errOut := runCLI([]string{"setup", root, "--yes", "--local"}, ""); code != 0 {
		t.Fatalf("first run, exit %d: %s %s", code, out, errOut)
	}
	ws := filepath.Join(home, ".atlas", "acme", "acme")
	file := filepath.Join(ws, "workspace.yaml")
	// Hand edits: a comment inside the list and an exclude.
	edited := strings.Replace(read(t, file), "  - git@github.com:acme/orders.git\n",
		"  - git@github.com:acme/orders.git\n  # kept by hand\n", 1) + "exclude:\n  - vendor\n"
	write(t, file, edited)
	repo := initRepo(t, root, "shipping", "git@github.com:acme/shipping.git")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"shipping-api\"\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")

	if code, out, errOut := runCLI([]string{"setup", root, "--yes", "--local"}, ""); code != 0 {
		t.Fatalf("re-run, exit %d: %s %s", code, out, errOut)
	}
	got := read(t, file)
	// The new clone is the only change: removing its line gives back the hand-edited file byte for byte.
	added := "  - git@github.com:acme/shipping.git\n"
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
	if code, out, errOut := runCLI([]string{"setup", root, "--yes", "--local"}, ""); code != 0 {
		t.Fatalf("first run, exit %d: %s %s", code, out, errOut)
	}
	file := filepath.Join(home, ".atlas", "acme", "acme", "workspace.yaml")
	edited := strings.Replace(read(t, file), "repositories:\n", "repositories:\n  - git@github.com:acme/legacy.git\n", 1)
	write(t, file, edited)

	// The scan still refuses a Map with a missing clone; workspace.yaml must survive that unchanged.
	code, out, errOut := runCLI([]string{"setup", root, "--yes", "--local"}, "")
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

func TestSetupInteractiveEnterTakesEveryDefault(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)

	code, out, errOut := runCLI([]string{"setup", root}, "\n\n\n")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	for _, want := range []string{"Found 2 repositories", "Map location", "Harnesses"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks the %q decision:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".atlas", "acme", "acme", "map.json")); err != nil {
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

func TestSetupLocalRefusesAMapThatAlreadyPublishes(t *testing.T) {
	setupHome(t)
	root := setupRoot(t)
	bare := bareRemote(t)
	write(t, filepath.Join(os.Getenv("HOME"), ".gitconfig"), "[url \""+bare+"\"]\n\tinsteadOf = https://example.com/acme/map.git\n")
	if code, out, errOut := runCLI([]string{"setup", root, "--yes", "--map", "https://example.com/acme/map.git"}, ""); code != 0 {
		t.Fatal(out, errOut)
	}
	if code, _, errOut := runCLI([]string{"setup", root, "--yes", "--local"}, ""); code == 0 || !strings.Contains(errOut, "already publishes") {
		t.Errorf("--local over a published Map should fail clearly, got %d %q", code, errOut)
	}
}
