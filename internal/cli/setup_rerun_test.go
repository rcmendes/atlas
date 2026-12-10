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
