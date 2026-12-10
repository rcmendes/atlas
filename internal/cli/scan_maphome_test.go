package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanWithoutRootUsesInRepositoryMapHostParent(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "orders")
	git(t, root, "init", "-q", "-b", "main", repo)
	git(t, repo, "remote", "add", "origin", "git@github.com:acme/orders.git")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	write(t, filepath.Join(repo, "src/lib.rs"), "")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	ws := filepath.Join(repo, ".atlas")
	write(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\n")

	code, _, errOut := runCLI([]string{"scan", "--workspace", ws}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	raw, readErr := os.ReadFile(filepath.Join(ws, "map.json"))
	if readErr != nil || !strings.Contains(string(raw), "acme/orders") {
		t.Fatalf("map.json: %v\n%s", readErr, raw)
	}
}
