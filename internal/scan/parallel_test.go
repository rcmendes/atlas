package scan_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/scan"
)

// gate is an Extractor that lets a test decide when each Repository's extraction ends and how many are open at once.
type gate struct {
	mu          sync.Mutex
	open, most  int
	before      func(name string)
	extractions int
}

func (*gate) Name() string       { return "gate" }
func (*gate) Stage() ports.Stage { return 0 }
func (g *gate) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	g.mu.Lock()
	g.open++
	g.extractions++
	g.most = max(g.most, g.open)
	g.mu.Unlock()
	if g.before != nil {
		g.before(string(v.Name()))
	}
	g.mu.Lock()
	g.open--
	g.mu.Unlock()
	return []domain.UnitFact{{UnitKey: domain.UnitKey(v.Name()), Source: ports.Source(v, "gate", "f")}}, nil
}

type parallelRig struct {
	t        *testing.T
	root, ws string
	cfg      core.Workspace
	gate     *gate
	written  []byte
}

func newParallelRig(t *testing.T, names ...string) *parallelRig {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	r := &parallelRig{t: t, root: t.TempDir(), ws: t.TempDir(), gate: &gate{}}
	for _, s := range names {
		n := repoName(t, s)
		if err := os.MkdirAll(filepath.Join(r.root, n.Folder()), 0o755); err != nil {
			t.Fatalf("os.MkdirAll(clone of %s): %v", s, err)
		}
		r.cfg.Repositories = append(r.cfg.Repositories, n)
	}
	return r
}

func (r *parallelRig) run(opts scan.Options) error {
	r.t.Helper()
	journal := filepath.Join(r.t.TempDir(), "scan.json")
	deps := scan.Deps{
		LoadWorkspace: func(string) (core.Workspace, error) { return r.cfg, nil },
		OpenRepository: func(_ string, n domain.RepositoryName, _ []string) (ports.RepositoryView, error) {
			return view{n}, nil
		},
		ReadDescriptor: func(ports.RepositoryView) (ports.Descriptor, error) { return ports.Descriptor{}, nil },
		Extractors:     func([]domain.ConventionRule) []ports.Extractor { return []ports.Extractor{r.gate} },
		ReadPrevious:   func(string) []core.MapUnit { return nil },
		WriteMap: func(_ string, repos []core.Repository, units []core.MapUnit, _ *core.History) error {
			var err error
			r.written, err = json.Marshal(struct {
				Repos []core.Repository
				Units []core.MapUnit
			}{repos, units})
			return err
		},
		JournalPath: func(string) (string, error) { return journal, nil },
	}
	_, err := scan.RunWithOptions(context.Background(), r.root, r.ws, slog.Default(), deps, opts)
	return err
}

func TestParallelScanMergesInWorkspaceOrderWhateverOrderRepositoriesFinishIn(t *testing.T) {
	names := []string{"acme/a", "acme/b", "acme/c"}
	serial := newParallelRig(t, names...)
	if err := serial.run(scan.Options{Jobs: 1}); err != nil {
		t.Fatalf("scan --jobs 1: %v", err)
	}

	par := newParallelRig(t, names...)
	// a waits for b, b waits for c: the Repositories finish in reverse workspace.yaml order.
	finished := map[string]chan struct{}{"acme/a": make(chan struct{}), "acme/b": make(chan struct{}), "acme/c": make(chan struct{})}
	waitFor := map[string]string{"acme/a": "acme/b", "acme/b": "acme/c"}
	par.gate.before = func(name string) {
		if dep, ok := waitFor[name]; ok {
			select {
			case <-finished[dep]:
			case <-time.After(5 * time.Second):
				t.Errorf("%s never saw %s finish: the Repositories did not run together", name, dep)
			}
		}
		close(finished[name])
	}
	if err := par.run(scan.Options{Jobs: 3}); err != nil {
		t.Fatalf("scan --jobs 3: %v", err)
	}
	if len(serial.written) == 0 || string(par.written) != string(serial.written) {
		t.Errorf("Map of --jobs 3 differs from --jobs 1:\n%s\nvs\n%s", par.written, serial.written)
	}
}

func TestParallelScanWritesTheSameProfileMembershipWhateverOrderRepositoriesFinishIn(t *testing.T) {
	// workspace.yaml order is first appearance across profiles: x lists c then a, y lists b and c.
	names := []string{"acme/c", "acme/a", "acme/b"}
	withProfiles := func(r *parallelRig) *parallelRig {
		r.cfg.Profiles = []core.WorkspaceProfile{
			{Name: "x", Repositories: []domain.RepositoryName{repoName(t, "acme/c"), repoName(t, "acme/a")}},
			{Name: "y", Repositories: []domain.RepositoryName{repoName(t, "acme/b"), repoName(t, "acme/c")}},
		}
		return r
	}
	serial := withProfiles(newParallelRig(t, names...))
	if err := serial.run(scan.Options{Jobs: 1}); err != nil {
		t.Fatalf("scan --jobs 1: %v", err)
	}

	par := withProfiles(newParallelRig(t, names...))
	// c waits for a, a waits for b: the Repositories finish in reverse workspace.yaml order.
	finished := map[string]chan struct{}{"acme/a": make(chan struct{}), "acme/b": make(chan struct{}), "acme/c": make(chan struct{})}
	waitFor := map[string]string{"acme/c": "acme/a", "acme/a": "acme/b"}
	par.gate.before = func(name string) {
		if dep, ok := waitFor[name]; ok {
			select {
			case <-finished[dep]:
			case <-time.After(5 * time.Second):
				t.Errorf("%s never saw %s finish: the Repositories did not run together", name, dep)
			}
		}
		close(finished[name])
	}
	if err := par.run(scan.Options{Jobs: 3}); err != nil {
		t.Fatalf("scan --jobs 3: %v", err)
	}
	if string(par.written) != string(serial.written) {
		t.Errorf("Map of --jobs 3 differs from --jobs 1:\n%s\nvs\n%s", par.written, serial.written)
	}
	for _, want := range []string{`"sha":"sha-acme/a","profiles":["x"]`, `"sha":"sha-acme/b","profiles":["y"]`, `"sha":"sha-acme/c","profiles":["x","y"]`} {
		if !strings.Contains(string(par.written), want) {
			t.Errorf("Map of --jobs 3 = %s, want it to contain %s", par.written, want)
		}
	}
}

func TestJobsBoundsTheRepositoriesOpenAtOnce(t *testing.T) {
	r := newParallelRig(t, "acme/a", "acme/b", "acme/c", "acme/d", "acme/e")
	r.gate.before = func(string) { time.Sleep(20 * time.Millisecond) }
	if err := r.run(scan.Options{Jobs: 2}); err != nil {
		t.Fatalf("scan --jobs 2: %v", err)
	}
	if r.gate.most > 2 {
		t.Errorf("Repositories open at once with --jobs 2 = %d, want at most 2", r.gate.most)
	}
	if r.gate.most < 2 {
		t.Errorf("Repositories open at once with --jobs 2 = %d, want the pool of 2 used", r.gate.most)
	}
}

func TestDefaultJobsIsTheSmallerOfTheCPUCountAndFour(t *testing.T) {
	for cpus, want := range map[int]int{1: 1, 2: 2, 4: 4, 8: 4, 64: 4} {
		if got := scan.DefaultJobs(cpus); got != want {
			t.Errorf("DefaultJobs(%d) = %d, want %d", cpus, got, want)
		}
	}
}

func TestScanWithoutJobsUsesTheDefaultPool(t *testing.T) {
	r := newParallelRig(t, "acme/a", "acme/b", "acme/c", "acme/d", "acme/e", "acme/f")
	r.gate.before = func(string) { time.Sleep(20 * time.Millisecond) }
	if err := r.run(scan.Options{}); err != nil {
		t.Fatalf("scan without --jobs: %v", err)
	}
	if want := scan.DefaultJobs(runtime.NumCPU()); r.gate.most > want {
		t.Errorf("Repositories open at once without --jobs = %d, want at most %d", r.gate.most, want)
	}
}

func TestNegativeJobsAreRefused(t *testing.T) {
	r := newParallelRig(t, "acme/a")
	err := r.run(scan.Options{Jobs: -1})
	if err == nil || !strings.Contains(err.Error(), "--jobs") {
		t.Errorf("scan --jobs -1 error = %v, want it to name --jobs", err)
	}
}

// runSerial scans with one worker, for tests whose fakes count calls without locking.
func runSerial(root, ws string, deps scan.Deps) (scan.Summary, error) {
	return scan.RunWithOptions(context.Background(), root, ws, slog.Default(), deps, scan.Options{Jobs: 1})
}
