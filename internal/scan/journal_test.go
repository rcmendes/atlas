package scan_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/runjournal"
	"github.com/rcmendes/atlas/internal/scan"
)

// journalFixture clones the named Repositories under a root and returns deps that record every
// Map write, with the Run journal kept in its own folder outside the Map folder.
func journalFixture(t *testing.T, cloned []string, missing ...string) (scan.Deps, string, string, string, *[]string) {
	t.Helper()
	root, ws, journalDir := t.TempDir(), t.TempDir(), t.TempDir()
	var names []domain.RepositoryName
	for _, s := range append(append([]string{}, cloned...), missing...) {
		names = append(names, repoName(t, s))
	}
	for _, s := range cloned {
		if err := os.MkdirAll(filepath.Join(root, repoName(t, s).Folder()), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var writes []string
	deps := scan.Deps{
		LoadWorkspace:  func(string) (core.Workspace, error) { return core.Workspace{Repositories: names}, nil },
		OpenRepository: func(_ string, n domain.RepositoryName, _ []string) (ports.RepositoryView, error) { return view{n}, nil },
		ReadDescriptor: func(ports.RepositoryView) (ports.Descriptor, error) { return ports.Descriptor{}, nil },
		Extractors: func([]domain.ConventionRule) []ports.Extractor {
			return []ports.Extractor{spy{new([][]domain.UnitFact)}}
		},
		ReadPrevious: func(string) []core.MapUnit { return nil },
		WriteMap: func(dir string, _ []core.Repository, _ []core.MapUnit, _ *core.History) error {
			writes = append(writes, dir)
			return nil
		},
		JournalPath: func(string) (string, error) { return filepath.Join(journalDir, "scan.json"), nil },
	}
	return deps, root, ws, filepath.Join(journalDir, "scan.json"), &writes
}

func TestScanQueuesEveryRepositoryAndLeavesNoJournalAfterACleanRun(t *testing.T) {
	deps, root, ws, journal, writes := journalFixture(t, []string{"acme/a", "acme/b", "acme/c"})
	var during *runjournal.Journal
	deps.WriteMap = func(string, []core.Repository, []core.MapUnit, *core.History) error {
		j, err := runjournal.Read(journal)
		if err != nil {
			t.Errorf("Read(%s) while the Map is written: %v", journal, err)
		}
		during = j
		*writes = append(*writes, "map")
		return nil
	}
	if _, err := scan.RunWithSummary(root, ws, slog.Default(), deps); err != nil {
		t.Fatal(err)
	}
	if len(*writes) != 1 {
		t.Fatalf("Map written %d times, want 1", len(*writes))
	}
	if during == nil || len(during.Items) != 3 {
		t.Fatalf("Work items while the Map was written = %+v, want one per Repository", during)
	}
	for i, want := range []string{"acme/a", "acme/b", "acme/c"} {
		it := during.Items[i]
		if it.Name != want || it.Status != runjournal.Done || len(it.Result) == 0 {
			t.Errorf("Work item %d = %+v, want %s done with its saved result", i, it, want)
		}
	}
	if _, err := os.Stat(journal); !os.IsNotExist(err) {
		t.Errorf("Stat(%s) = %v, want the Run journal deleted after a clean run", journal, err)
	}
}

func TestScanWithAMissingCloneKeepsTheJournalAndWritesNoMap(t *testing.T) {
	deps, root, ws, journal, writes := journalFixture(t, []string{"acme/a", "acme/b"}, "acme/ghost")
	_, err := scan.RunWithSummary(root, ws, slog.Default(), deps)
	if err == nil || !strings.Contains(err.Error(), "acme/ghost: no clone found") {
		t.Fatalf("RunWithSummary error = %v, want it to name acme/ghost with its reason", err)
	}
	if len(*writes) != 0 {
		t.Errorf("Map written %d times, want the Map left unchanged", len(*writes))
	}
	j, rerr := runjournal.Read(journal)
	if rerr != nil {
		t.Fatalf("Read(%s) after a failed scan: %v", journal, rerr)
	}
	got := map[string]runjournal.Item{}
	for _, it := range j.Items {
		got[it.Name] = it
	}
	for _, n := range []string{"acme/a", "acme/b"} {
		if got[n].Status != runjournal.Done || len(got[n].Result) == 0 {
			t.Errorf("Work item %s = %+v, want done with its saved result", n, got[n])
		}
	}
	g := got["acme/ghost"]
	if g.Status != runjournal.Failed || !strings.Contains(g.Reason, "no clone found") || g.Attempts != 1 {
		t.Errorf("Work item acme/ghost = %+v, want failed once (not retried) with its reason", g)
	}
}
