package scan_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/runjournal"
	"github.com/rcmendes/atlas/internal/scan"
)

// shaView is a Repository view whose SHA the test controls.
type shaView struct {
	view
	sha string
}

func (v shaView) SHA() string { return v.sha }

// recorder is an Extractor that records each Repository it extracts and runs a hook afterwards.
type recorder struct {
	scanned *[]string
	after   func(name string)
}

func (recorder) Name() string       { return "recorder" }
func (recorder) Stage() ports.Stage { return 0 }
func (r recorder) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	*r.scanned = append(*r.scanned, string(v.Name()))
	if r.after != nil {
		r.after(string(v.Name()))
	}
	return []domain.UnitFact{{UnitKey: domain.UnitKey(v.Name()), Source: ports.Source(v, "recorder", "f")}}, nil
}

// partialFor is an Extractor that reads the named Repository only partly and every other one in full.
type partialFor struct{ name string }

func (partialFor) Name() string       { return "partial" }
func (partialFor) Stage() ports.Stage { return 0 }
func (p partialFor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	if p.name != "" && string(v.Name()) == p.name {
		return nil, ports.Partial{Warnings: ports.Warnings{"time budget spent"}}
	}
	return nil, nil
}

// resumeRig is a machine with three cloned Repositories, a controllable workspace.yaml and SHAs,
// and a Run journal of its own.
type resumeRig struct {
	t        *testing.T
	root, ws string
	journal  string
	cfg      core.Workspace
	shas     map[string]string
	scanned  []string
	after    func(name string)
	maps     [][]core.MapUnit
	repoSets [][]core.Repository
	// version is the Atlas version the scans run as; "" (like dev) never reuses a cached result.
	version string
	// partial names a Repository whose extraction stops early, as a time budget does.
	partial string
}

func newResumeRig(t *testing.T) *resumeRig {
	t.Helper()
	r := &resumeRig{t: t, root: t.TempDir(), ws: t.TempDir(), shas: map[string]string{}}
	r.journal = filepath.Join(t.TempDir(), "scan.json")
	for _, s := range []string{"acme/a", "acme/b", "acme/c"} {
		n := repoName(t, s)
		if err := os.MkdirAll(filepath.Join(r.root, n.Folder()), 0o755); err != nil {
			t.Fatalf("os.MkdirAll(clone of %s): %v", s, err)
		}
		r.cfg.Repositories = append(r.cfg.Repositories, n)
		r.shas[s] = "sha-" + s
	}
	return r
}

func (r *resumeRig) deps() scan.Deps {
	return scan.Deps{
		LoadWorkspace: func(string) (core.Workspace, error) { return r.cfg, nil },
		OpenRepository: func(_ string, n domain.RepositoryName, _ []string) (ports.RepositoryView, error) {
			return shaView{view: view{n}, sha: r.shas[string(n)]}, nil
		},
		ReadDescriptor: func(ports.RepositoryView) (ports.Descriptor, error) { return ports.Descriptor{}, nil },
		Extractors: func([]domain.ConventionRule) []ports.Extractor {
			return []ports.Extractor{recorder{scanned: &r.scanned, after: r.after}, partialFor{r.partial}}
		},
		ReadPrevious: func(string) []core.MapUnit { return nil },
		WriteMap: func(_ string, repos []core.Repository, units []core.MapUnit, _ *core.History) error {
			r.repoSets = append(r.repoSets, repos)
			r.maps = append(r.maps, units)
			return nil
		},
		JournalPath: func(string) (string, error) { return r.journal, nil },
		Version:     r.version,
	}
}

func (r *resumeRig) run(ctx context.Context, opts scan.Options) error {
	r.t.Helper()
	r.scanned = nil
	opts.Jobs = 1 // these tests count on one Repository at a time
	_, err := scan.RunWithOptions(ctx, r.root, r.ws, slog.Default(), r.deps(), opts)
	return err
}

// interruptAfter makes the run cancel its context once n Repositories have been extracted.
func (r *resumeRig) interruptAfter(n int, cancel context.CancelFunc) {
	r.after = func(string) {
		if len(r.scanned) == n {
			cancel()
		}
	}
}

func (r *resumeRig) statuses() map[string]runjournal.Status {
	r.t.Helper()
	j, err := runjournal.Read(r.journal)
	if err != nil {
		r.t.Fatalf("runjournal.Read(%s): %v", r.journal, err)
	}
	got := map[string]runjournal.Status{}
	for _, it := range j.Items {
		got[it.Name] = it.Status
	}
	return got
}

func (r *resumeRig) interrupted() {
	r.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.interruptAfter(2, cancel)
	err := r.run(ctx, scan.Options{})
	r.after = nil
	if !errors.Is(err, scan.ErrInterrupted) {
		r.t.Fatalf("interrupted scan error = %v, want scan.ErrInterrupted", err)
	}
}

func TestInterruptedScanKeepsAValidJournalWithNothingInProgress(t *testing.T) {
	r := newResumeRig(t)
	r.interrupted()
	want := map[string]runjournal.Status{"acme/a": runjournal.Done, "acme/b": runjournal.Done, "acme/c": runjournal.Pending}
	if got := r.statuses(); !reflect.DeepEqual(got, want) {
		t.Errorf("Work item statuses after an interrupt = %v, want %v", got, want)
	}
	if len(r.maps) != 0 {
		t.Errorf("Map written %d times after an interrupt, want 0", len(r.maps))
	}
}

func TestResumeScansOnlyTheUnfinishedRepositoryAndWritesTheSameMap(t *testing.T) {
	r := newResumeRig(t)
	r.interrupted()
	if err := r.run(context.Background(), scan.Options{Resume: true}); err != nil {
		t.Fatalf("resumed scan: %v", err)
	}
	if want := []string{"acme/c"}; !reflect.DeepEqual(r.scanned, want) {
		t.Errorf("Repositories scanned on --resume = %v, want %v", r.scanned, want)
	}
	if _, err := os.Stat(r.journal); !os.IsNotExist(err) {
		t.Errorf("Stat(journal) = %v, want it deleted after the resumed run finished", err)
	}

	whole := newResumeRig(t)
	whole.root = r.root
	if err := whole.run(context.Background(), scan.Options{}); err != nil {
		t.Fatalf("uninterrupted scan: %v", err)
	}
	if len(r.maps) != 1 || len(whole.maps) != 1 {
		t.Fatalf("Maps written: resumed %d, uninterrupted %d, want 1 each", len(r.maps), len(whole.maps))
	}
	if !reflect.DeepEqual(r.maps[0], whole.maps[0]) || !reflect.DeepEqual(r.repoSets[0], whole.repoSets[0]) {
		t.Errorf("resumed Map differs from the uninterrupted one:\n%+v\nvs\n%+v", r.maps[0], whole.maps[0])
	}
}

func TestResumeScansAgainARepositoryWhoseSHAChanged(t *testing.T) {
	r := newResumeRig(t)
	r.interrupted()
	r.shas["acme/b"] = "newer"
	if err := r.run(context.Background(), scan.Options{Resume: true}); err != nil {
		t.Fatalf("resumed scan: %v", err)
	}
	if want := []string{"acme/b", "acme/c"}; !reflect.DeepEqual(r.scanned, want) {
		t.Errorf("Repositories scanned on --resume = %v, want %v", r.scanned, want)
	}
	if len(r.repoSets) != 1 {
		t.Fatalf("Map written %d times, want 1", len(r.repoSets))
	}
	for _, repo := range r.repoSets[0] {
		if repo.Name == repoName(t, "acme/b") && repo.SHA != "newer" {
			t.Errorf("Map holds acme/b at %s, want the new SHA", repo.SHA)
		}
	}
}

func TestResumeScansEveryRepositoryWhenWorkspaceYamlChanged(t *testing.T) {
	r := newResumeRig(t)
	r.interrupted()
	r.cfg.Exclude = []string{"vendor"}
	if err := r.run(context.Background(), scan.Options{Resume: true}); err != nil {
		t.Fatalf("resumed scan: %v", err)
	}
	if want := []string{"acme/a", "acme/b", "acme/c"}; !reflect.DeepEqual(r.scanned, want) {
		t.Errorf("Repositories scanned on --resume = %v, want %v", r.scanned, want)
	}
}

func TestFreshDiscardsTheJournalAndScansEveryRepository(t *testing.T) {
	r := newResumeRig(t)
	r.interrupted()
	if err := r.run(context.Background(), scan.Options{Fresh: true}); err != nil {
		t.Fatalf("fresh scan: %v", err)
	}
	if want := []string{"acme/a", "acme/b", "acme/c"}; !reflect.DeepEqual(r.scanned, want) {
		t.Errorf("Repositories scanned on --fresh = %v, want %v", r.scanned, want)
	}
	if _, err := os.Stat(r.journal); !os.IsNotExist(err) {
		t.Errorf("Stat(journal) = %v, want it deleted after the fresh run finished", err)
	}
}

func TestFreshIgnoresAJournalThatCannotBeRead(t *testing.T) {
	r := newResumeRig(t)
	if err := os.WriteFile(r.journal, []byte("not json"), 0o600); err != nil {
		t.Fatalf("os.WriteFile(%s): %v", r.journal, err)
	}
	if err := r.run(context.Background(), scan.Options{Fresh: true}); err != nil {
		t.Fatalf("fresh scan over a damaged journal: %v", err)
	}
	if len(r.scanned) != 3 {
		t.Errorf("Repositories scanned = %v, want all 3", r.scanned)
	}
}

func TestPlainScanRefusesToOverwriteAnUnfinishedJournal(t *testing.T) {
	r := newResumeRig(t)
	r.interrupted()
	before, err := os.ReadFile(r.journal)
	if err != nil {
		t.Fatalf("os.ReadFile(%s): %v", r.journal, err)
	}
	err = r.run(context.Background(), scan.Options{})
	if err == nil || !strings.Contains(err.Error(), "--resume") || !strings.Contains(err.Error(), "--fresh") {
		t.Fatalf("plain scan error = %v, want it to offer --resume and --fresh", err)
	}
	if len(r.scanned) != 0 || len(r.maps) != 0 {
		t.Errorf("scanned %v, maps %d, want nothing done", r.scanned, len(r.maps))
	}
	after, err := os.ReadFile(r.journal)
	if err != nil || string(after) != string(before) {
		t.Errorf("journal changed by the refused scan: %v", err)
	}
}

func TestResumeWithNoJournalScansEveryRepository(t *testing.T) {
	r := newResumeRig(t)
	if err := r.run(context.Background(), scan.Options{Resume: true}); err != nil {
		t.Fatalf("resumed scan with no journal: %v", err)
	}
	if len(r.scanned) != 3 {
		t.Errorf("Repositories scanned = %v, want all 3", r.scanned)
	}
}

func TestResumeAndFreshTogetherAreRefused(t *testing.T) {
	r := newResumeRig(t)
	err := r.run(context.Background(), scan.Options{Resume: true, Fresh: true})
	if err == nil || !strings.Contains(err.Error(), "--resume and --fresh") {
		t.Errorf("error = %v, want it to say --resume and --fresh cannot be combined", err)
	}
}

func TestInterruptDuringTheLastRepositoryReturnsInterruptedWritesNoMapAndKeepsTheJournal(t *testing.T) {
	for name, repos := range map[string]int{"last of several": 3, "only": 1} {
		t.Run(name, func(t *testing.T) {
			r := newResumeRig(t)
			r.cfg.Repositories = r.cfg.Repositories[:repos]
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r.interruptAfter(repos, cancel)
			err := r.run(ctx, scan.Options{})
			if !errors.Is(err, scan.ErrInterrupted) {
				t.Fatalf("scan interrupted during its last Repository: error = %v, want scan.ErrInterrupted", err)
			}
			if len(r.maps) != 0 {
				t.Errorf("Map written %d times after an interrupt, want 0", len(r.maps))
			}
			if _, statErr := os.Stat(r.journal); statErr != nil {
				t.Errorf("Run journal after an interrupt: %v, want it kept", statErr)
			}
		})
	}
}

func TestResumeWarnsWhenClosingAReopenedViewFails(t *testing.T) {
	r := newResumeRig(t)
	r.interrupted()
	deps := r.deps()
	deps.OpenRepository = func(_ string, n domain.RepositoryName, _ []string) (ports.RepositoryView, error) {
		return failingCloseView{view{n}}, nil
	}
	var logs bytes.Buffer
	_, err := scan.RunWithOptions(context.Background(), r.root, r.ws, slog.New(slog.NewTextHandler(&logs, nil)), deps, scan.Options{Resume: true, Jobs: 1})
	if err != nil {
		t.Fatalf("resumed scan: %v", err)
	}
	if !strings.Contains(logs.String(), "saved result") || !strings.Contains(logs.String(), "no such process") {
		t.Errorf("resumed scan logged %q, want a warning that closing a reopened view failed", logs.String())
	}
}
