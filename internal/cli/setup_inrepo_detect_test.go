package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupInsideARepositorySubdirectoryUsesTheRepositoryRoot(t *testing.T) {
	setupHome(t)
	root := monoRoot(t)
	sub := filepath.Join(root, "src")
	write(t, filepath.Join(sub, "lib.rs"), "")

	code, _, errOut := runCLI([]string{"setup", sub, "--yes"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(root, ".atlas", "map.json")); err != nil {
		t.Error("the Map did not land at the Repository root:", err)
	}
	if _, err := os.Stat(filepath.Join(sub, ".atlas")); err == nil {
		t.Error("the Map must not land in the subdirectory")
	}
}

func TestSetupFolderOfClonesInsideAGitWorkTreeStaysDedicated(t *testing.T) {
	home := setupHome(t)
	// ~/code under a dotfiles home repository: the folder of clones must win.
	dotfiles := t.TempDir()
	git(t, dotfiles, "init", "-q", "-b", "main")
	git(t, dotfiles, "remote", "add", "origin", "git@github.com:me/dotfiles.git")
	root := filepath.Join(dotfiles, "code")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"orders", "billing"} {
		repo := initRepo(t, root, n, "git@github.com:acme/"+n+".git")
		write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \""+n+"-api\"\n")
		git(t, repo, "add", ".")
		git(t, repo, "commit", "-q", "-m", "init")
	}

	code, out, errOut := runCLI([]string{"setup", root, "--yes"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if !strings.Contains(out, "Found 2 repositories") {
		t.Errorf("sibling clones were not discovered:\n%s", out)
	}
	ws := filepath.Join(home, ".atlas", "code", "code")
	if _, err := os.Stat(filepath.Join(ws, "map.json")); err != nil {
		t.Error("dedicated Map was not written:", err)
	}
	if _, err := os.Stat(filepath.Join(dotfiles, ".atlas")); err == nil {
		t.Error("the dotfiles repository must not gain an in-Repository Map")
	}
}
