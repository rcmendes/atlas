package cli_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/apoema/atlas/internal/cli"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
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

type mapFilesExtractor struct{ seen *[]string }

func (mapFilesExtractor) Name() string       { return "map-files" }
func (mapFilesExtractor) Stage() ports.Stage { return ports.Structure }
func (x mapFilesExtractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	*x.seen = v.Files()
	return nil, nil
}

func TestScanNeverExtractsTheInRepositoryMapFolder(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "orders")
	git(t, root, "init", "-q", "-b", "main", repo)
	git(t, repo, "remote", "add", "origin", "git@github.com:acme/orders.git")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	ws := filepath.Join(repo, ".atlas")
	write(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\n")
	write(t, filepath.Join(ws, "notes.md"), "not a Unit source")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")

	var seen []string
	defer cli.WithExtractors(mapFilesExtractor{seen: &seen})()
	code, _, errOut := runCLI([]string{"scan", "--workspace", ws}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for file := range slices.Values(seen) {
		if file == ".atlas" || strings.HasPrefix(file, ".atlas/") {
			t.Fatalf("extractor saw Map file %s in %v", file, seen)
		}
	}
	if len(seen) == 0 {
		t.Fatal("the probe extractor did not run")
	}
}
