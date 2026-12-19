package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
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
	// The SSH and HTTPS spellings of the same origin both match.
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("https://github.com/acme/orders.git"))

	code, _, errOut := runCLI([]string{"-C", ws, "scan"}, "")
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
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git"))
	write(t, filepath.Join(ws, "notes.md"), "not a Unit source")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")

	var seen []string
	defer cli.WithExtractors(mapFilesExtractor{seen: &seen})()
	code, _, errOut := runCLI([]string{"-C", ws, "scan"}, "")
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

func TestMapOnlyCommitDoesNotCiteRequirements(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "orders")
	git(t, root, "init", "-q", "-b", "main", repo)
	git(t, repo, "remote", "add", "origin", "git@github.com:acme/orders.git")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	ws := filepath.Join(repo, ".atlas")
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git")+"requirements:\n  pattern: 'REQ-[0-9]+'\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	initialSHA := git(t, repo, "rev-parse", "HEAD")

	write(t, filepath.Join(ws, "notes.md"), "only the Map changed")
	git(t, repo, "add", ".atlas")
	git(t, repo, "commit", "-q", "-m", "REQ-9 refresh the Map")
	code, _, errOut := runCLI([]string{"-C", ws, "scan"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Repositories []struct{ SHA string }
		Units        []struct {
			Key          string
			Requirements []struct{ ID string }
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 1 || len(m.Repositories) != 1 {
		t.Fatalf("%v\n%s", err, raw)
	}
	if len(m.Units[0].Requirements) != 0 {
		t.Fatalf("a Map-only commit cited Requirements: %+v", m.Units[0].Requirements)
	}
	if m.Repositories[0].SHA != initialSHA {
		t.Fatalf("a Map-only commit moved the scanned SHA to %s, want %s", m.Repositories[0].SHA, initialSHA)
	}
}

func TestScanWithoutRootFindsSiblingRepositories(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"hub", "billing"} {
		repo := filepath.Join(root, name)
		git(t, root, "init", "-q", "-b", "main", repo)
		git(t, repo, "remote", "add", "origin", "git@github.com:acme/"+name+".git")
		write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \""+name+"\"\nversion = \"0.1.0\"\n")
		git(t, repo, "add", ".")
		git(t, repo, "commit", "-q", "-m", "init")
	}
	ws := filepath.Join(root, "hub", ".atlas")
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/hub.git", "git@github.com:acme/billing.git"))

	code, _, errOut := runCLI([]string{"-C", ws, "scan"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"acme/hub", "acme/billing"} {
		if !strings.Contains(string(raw), `"key": "`+want+`"`) {
			t.Fatalf("map.json lacks %s:\n%s", want, raw)
		}
	}
}

func TestMapOnlyChangesDoNotStaleARootUnitProfile(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "orders")
	git(t, root, "init", "-q", "-b", "main", repo)
	git(t, repo, "remote", "add", "origin", "git@github.com:acme/orders.git")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	ws := filepath.Join(repo, ".atlas")
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git"))
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")

	code, _, errOut := runCLI([]string{"-C", ws, "scan"}, "")
	if code != 0 {
		t.Fatalf("scan exit %d: %s", code, errOut)
	}
	if code, _, errs := enrich(t, ws, goodProfile, "apply", "acme/orders"); code != 0 {
		t.Fatalf("apply exit %d: %s", code, errs)
	}
	git(t, repo, "add", ".atlas")
	git(t, repo, "commit", "-q", "-m", "scan output")
	write(t, filepath.Join(ws, "notes.md"), "only the Map changed again")
	git(t, repo, "add", ".atlas")
	git(t, repo, "commit", "-q", "-m", "more Map output")

	code, _, errOut = runCLI([]string{"-C", ws, "scan"}, "")
	if code != 0 {
		t.Fatalf("rescan exit %d: %s", code, errOut)
	}
	if p := pendingOf(t, ws); len(p.Units) != 0 {
		t.Fatalf("Map-only changes made the root Unit profile pending: %+v", p)
	}
}

func TestScanWithoutRootValidatesTheHostRepository(t *testing.T) {
	t.Run("no origin", func(t *testing.T) {
		root := t.TempDir()
		repo := filepath.Join(root, "orders")
		git(t, root, "init", "-q", "-b", "main", repo)
		ws := filepath.Join(repo, ".atlas")
		write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git"))

		code, _, errOut := runCLI([]string{"-C", ws, "scan"}, "")
		if code != 1 {
			t.Fatalf("exit %d: %s", code, errOut)
		}
		for _, want := range []string{"no origin remote", "Unit keys need the remote name", "--root"} {
			if !strings.Contains(errOut, want) {
				t.Errorf("stderr lacks %q:\n%s", want, errOut)
			}
		}
	})
	t.Run("different host with the same repository name", func(t *testing.T) {
		root := t.TempDir()
		repo := filepath.Join(root, "orders")
		git(t, root, "init", "-q", "-b", "main", repo)
		git(t, repo, "remote", "add", "origin", "git@gitlab.com:acme/orders.git")
		ws := filepath.Join(repo, ".atlas")
		write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git"))

		code, _, errOut := runCLI([]string{"-C", ws, "scan"}, "")
		if code != 1 || !strings.Contains(errOut, "gitlab.com/acme/orders") || !strings.Contains(errOut, "not a Core Repository") {
			t.Fatalf("exit %d:\n%s", code, errOut)
		}
	})
	t.Run("not listed", func(t *testing.T) {
		root := t.TempDir()
		repo := filepath.Join(root, "orders")
		git(t, root, "init", "-q", "-b", "main", repo)
		git(t, repo, "remote", "add", "origin", "git@github.com:acme/orders.git")
		ws := filepath.Join(repo, ".atlas")
		write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/other.git"))

		code, _, errOut := runCLI([]string{"-C", ws, "scan"}, "")
		if code != 1 {
			t.Fatalf("exit %d: %s", code, errOut)
		}
		for _, want := range []string{"github.com/acme/orders", "not a Core Repository"} {
			if !strings.Contains(errOut, want) {
				t.Errorf("stderr lacks %q:\n%s", want, errOut)
			}
		}
	})
	t.Run("not listed, with --root", func(t *testing.T) {
		root := t.TempDir()
		repo := filepath.Join(root, "orders")
		git(t, root, "init", "-q", "-b", "main", repo)
		git(t, repo, "remote", "add", "origin", "git@github.com:acme/orders.git")
		ws := filepath.Join(repo, ".atlas")
		write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/other.git"))

		code, _, errOut := runCLI([]string{"-C", ws, "scan", "--root", root}, "")
		if code != 1 || !strings.Contains(errOut, "github.com/acme/orders") || !strings.Contains(errOut, "not a Core Repository") {
			t.Fatalf("exit %d:\n%s", code, errOut)
		}
	})
}

func TestScanLinksRequirementsThroughTheTemplate(t *testing.T) {
	for _, tc := range []struct{ yaml, wantURL string }{
		{"  url: https://tracker.example/browse/{id}\n", "https://tracker.example/browse/PAY-1"},
		{"", ""},
	} {
		root := t.TempDir()
		repo := filepath.Join(root, "orders")
		git(t, root, "init", "-q", "-b", "main", repo)
		git(t, repo, "remote", "add", "origin", "git@github.com:acme/orders.git")
		write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
		write(t, filepath.Join(repo, "src/lib.rs"), "")
		git(t, repo, "add", ".")
		git(t, repo, "commit", "-q", "-m", "PAY-1 init")
		ws := filepath.Join(repo, ".atlas")
		write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git")+"requirements:\n  pattern: 'PAY-[0-9]+'\n"+tc.yaml)
		if code, _, errOut := runCLI([]string{"-C", ws, "scan"}, ""); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut)
		}
		raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Units []struct{ Requirements []struct{ ID, URL string } }
		}
		if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 1 || len(m.Units[0].Requirements) != 1 {
			t.Fatalf("%v\n%s", err, raw)
		}
		if r := m.Units[0].Requirements[0]; r.ID != "PAY-1" || r.URL != tc.wantURL {
			t.Fatalf("%+v, want url %q", r, tc.wantURL)
		}
		md, err := os.ReadFile(filepath.Join(ws, "units", "acme__orders.md"))
		if err != nil {
			t.Fatal(err)
		}
		want := "- PAY-1 ("
		if tc.wantURL != "" {
			want = "- [PAY-1](" + tc.wantURL + ") ("
		}
		if !strings.Contains(string(md), want) {
			t.Fatalf("markdown lacks %q:\n%s", want, md)
		}
	}
}

func TestEnrichRefusesAnInRepositoryMapWhoseHostIsNotACoreRepository(t *testing.T) {
	setupHome(t)
	root := t.TempDir()
	repo := filepath.Join(root, "orders")
	git(t, root, "init", "-q", "-b", "main", repo)
	git(t, repo, "remote", "add", "origin", "git@github.com:acme/orders.git")
	ws := filepath.Join(repo, ".atlas")
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/other.git"))
	write(t, filepath.Join(ws, "map.json"), "{}")

	for _, args := range [][]string{{"enrich"}, {"enrich", "claim"}, {"enrich", "pending"}} {
		code, _, errOut := runCLI(append([]string{"-C", ws}, args...), "")
		if code != 1 || !strings.Contains(errOut, "github.com/acme/orders") || !strings.Contains(errOut, "not a Core Repository") {
			t.Errorf("atlas %s on a mis-hosted In-Repository Map: exit %d, want 1 naming the host:\n%s", strings.Join(args, " "), code, errOut)
		}
	}
}
