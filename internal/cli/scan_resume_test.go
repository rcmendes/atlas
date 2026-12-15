package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// scannedExtractor records the Repositories it extracts.
type scannedExtractor struct{ seen *[]string }

func (scannedExtractor) Name() string       { return "scanned" }
func (scannedExtractor) Stage() ports.Stage { return ports.Structure }
func (x scannedExtractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	*x.seen = append(*x.seen, string(v.Name()))
	return nil, nil
}

const twoRepositories = "repositories:\n  - git@github.com:acme/orders.git\n  - https://github.com/acme/ghost.git\n"

// failedScan leaves a Run journal behind: acme/orders is done, acme/ghost has no clone yet.
func failedScan(t *testing.T) (root, ws string) {
	t.Helper()
	ownJournals(t)
	root, ws, _ = fixture(t)
	write(t, filepath.Join(ws, "workspace.yaml"), twoRepositories)
	if code, _, errOut := scanCLI(root, ws); code == 0 {
		t.Fatalf("scan without the acme/ghost clone exited 0, want a failure:\n%s", errOut)
	}
	if got := journals(t); len(got) != 1 {
		t.Fatalf("Run journals after the failed scan = %v, want 1", got)
	}
	return root, ws
}

// cloneGhost adds the missing clone of acme/ghost under root.
func cloneGhost(t *testing.T, root string) {
	t.Helper()
	repo := filepath.Join(root, "ghost")
	git(t, root, "init", "-q", "-b", "main", repo)
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"ghost-api\"\nversion = \"0.1.0\"\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
}

func mapText(t *testing.T, ws string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatalf("os.ReadFile(map.json): %v", err)
	}
	return string(raw)
}

func TestResumeScansOnlyTheRepositoryThatFailedAndWritesTheUninterruptedMap(t *testing.T) {
	root, ws := failedScan(t)
	cloneGhost(t, root)
	var seen []string
	defer cli.WithExtractors(scannedExtractor{seen: &seen})()
	if code, out, errOut := scanCLI(root, ws, "--resume"); code != 0 {
		t.Fatalf("scan --resume: exit %d: %s%s", code, out, errOut)
	}
	if want := "acme/ghost"; len(seen) != 1 || seen[0] != want {
		t.Errorf("Repositories scanned by --resume = %v, want only %s", seen, want)
	}
	if got := journals(t); len(got) != 0 {
		t.Errorf("Run journals after the resumed scan = %v, want none", got)
	}

	whole := t.TempDir()
	write(t, filepath.Join(whole, "workspace.yaml"), twoRepositories)
	if code, out, errOut := scanCLI(root, whole); code != 0 {
		t.Fatalf("uninterrupted scan: exit %d: %s%s", code, out, errOut)
	}
	if got, want := mapText(t, ws), mapText(t, whole); got != want {
		t.Errorf("resumed map.json differs from the uninterrupted one:\n%s\nvs\n%s", got, want)
	}
}

func TestPlainScanAfterAFailedOneOffersResumeAndFresh(t *testing.T) {
	root, ws := failedScan(t)
	cloneGhost(t, root)
	code, _, errOut := scanCLI(root, ws)
	if code == 0 || !strings.Contains(errOut, "--resume") || !strings.Contains(errOut, "--fresh") {
		t.Fatalf("plain scan: exit %d, want a refusal offering --resume and --fresh:\n%s", code, errOut)
	}
	if got := journals(t); len(got) != 1 {
		t.Errorf("Run journals after the refused scan = %v, want the unfinished one kept", got)
	}
}

func TestFreshScansEveryRepositoryAndRemovesTheJournal(t *testing.T) {
	root, ws := failedScan(t)
	cloneGhost(t, root)
	var seen []string
	defer cli.WithExtractors(scannedExtractor{seen: &seen})()
	if code, out, errOut := scanCLI(root, ws, "--fresh"); code != 0 {
		t.Fatalf("scan --fresh: exit %d: %s%s", code, out, errOut)
	}
	if len(seen) != 2 {
		t.Errorf("Repositories scanned by --fresh = %v, want both", seen)
	}
	if got := journals(t); len(got) != 0 {
		t.Errorf("Run journals after the fresh scan = %v, want none", got)
	}
}

func TestResumeAndFreshTogetherAreRefused(t *testing.T) {
	ownJournals(t)
	root, ws, _ := fixture(t)
	code, _, errOut := scanCLI(root, ws, "--resume", "--fresh")
	if code == 0 || !strings.Contains(errOut, "--resume and --fresh cannot be used together") {
		t.Errorf("exit %d, want the combination refused:\n%s", code, errOut)
	}
}

func TestEnrichRejectsResumeAndFreshUntilItSupportsThem(t *testing.T) {
	ownJournals(t)
	for _, flag := range []string{"--resume", "--fresh"} {
		_, ws, _ := fixture(t)
		code, _, errOut := runCLI([]string{"-C", ws, "enrich", flag}, "")
		if code == 0 || !strings.Contains(errOut, "enrich does not support "+flag+" yet") {
			t.Errorf("atlas enrich %s: exit %d, want it rejected with a clear message:\n%s", flag, code, errOut)
		}
	}
}
