package scan_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/scan"
)

// reuseRig is a resumeRig whose scans run as a release build, so they keep and reuse the scan cache.
func reuseRig(t *testing.T) *resumeRig {
	t.Helper()
	r := newResumeRig(t)
	r.version = "v1.0.0"
	return r
}

func (r *resumeRig) cache() string { return filepath.Join(filepath.Dir(r.journal), "scan-cache.json") }

// mustRun runs a scan that must succeed and returns the Repositories it extracted.
func (r *resumeRig) mustRun(opts scan.Options) []string {
	r.t.Helper()
	if err := r.run(context.Background(), opts); err != nil {
		r.t.Fatalf("scan: %v", err)
	}
	return r.scanned
}

// sameAsFresh checks the last Map written equals the Map a --fresh scan of the same state writes.
func (r *resumeRig) sameAsFresh() {
	r.t.Helper()
	units, repos := r.maps[len(r.maps)-1], r.repoSets[len(r.repoSets)-1]
	r.mustRun(scan.Options{Fresh: true})
	if !reflect.DeepEqual(units, r.maps[len(r.maps)-1]) || !reflect.DeepEqual(repos, r.repoSets[len(r.repoSets)-1]) {
		r.t.Fatalf("Map after reuse differs from a --fresh scan:\nunits %+v\nfresh %+v", units, r.maps[len(r.maps)-1])
	}
}

var all = []string{"acme/a", "acme/b", "acme/c"}

func TestUnchangedScanReusesEveryRepositoryAndLogsTheCounts(t *testing.T) {
	r := reuseRig(t)
	r.mustRun(scan.Options{})
	var logs bytes.Buffer
	_, err := scan.RunWithOptions(context.Background(), r.root, r.ws, slog.New(slog.NewTextHandler(&logs, nil)), r.deps(), scan.Options{Jobs: 1})
	if err != nil {
		t.Fatalf("second scan: %v", err)
	}
	if len(r.scanned) != 3 {
		t.Fatalf("second scan extracted %v, want nothing", r.scanned[3:])
	}
	if !strings.Contains(logs.String(), "reused=3 scanned=0") {
		t.Fatalf("scan log does not count the reuses:\n%s", logs.String())
	}
	if _, err := os.Stat(r.journal); !os.IsNotExist(err) {
		t.Fatalf("Run journal kept after a successful scan: %v", err)
	}
	r.sameAsFresh()
}

func TestNewCommitScansOnlyThatRepository(t *testing.T) {
	r := reuseRig(t)
	r.mustRun(scan.Options{})
	r.shas["acme/b"] = "sha-b2"
	if got := r.mustRun(scan.Options{}); !reflect.DeepEqual(got, []string{"acme/b"}) {
		t.Fatalf("scan after a commit in acme/b extracted %v, want [acme/b]", got)
	}
	r.sameAsFresh()
}

func TestEachChangedKeyScansEveryRepository(t *testing.T) {
	cases := map[string]func(r *resumeRig) scan.Options{
		"workspace setting": func(r *resumeRig) scan.Options {
			r.cfg.Exclude = []string{"docs"}
			return scan.Options{}
		},
		"Atlas version": func(r *resumeRig) scan.Options { r.version = "v1.0.1"; return scan.Options{} },
		"dev version":   func(r *resumeRig) scan.Options { r.version = "dev"; return scan.Options{} },
		"no version":    func(r *resumeRig) scan.Options { r.version = ""; return scan.Options{} },
		"--fresh":       func(*resumeRig) scan.Options { return scan.Options{Fresh: true} },
		"corrupt cache": func(r *resumeRig) scan.Options {
			if err := os.WriteFile(r.cache(), []byte("{not json"), 0o600); err != nil {
				r.t.Fatal(err)
			}
			return scan.Options{}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := reuseRig(t)
			r.mustRun(scan.Options{})
			if got := r.mustRun(change(r)); !reflect.DeepEqual(got, all) {
				t.Fatalf("scan after a changed %s extracted %v, want every Repository", name, got)
			}
		})
	}
}

func TestDevBuildNeverWritesTheCache(t *testing.T) {
	r := newResumeRig(t)
	r.mustRun(scan.Options{})
	if _, err := os.Stat(r.cache()); !os.IsNotExist(err) {
		t.Fatalf("a dev build wrote the scan cache: %v", err)
	}
}

func TestCorruptCacheWarnsAndIsReplaced(t *testing.T) {
	r := reuseRig(t)
	if err := os.WriteFile(r.cache(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	if _, err := scan.RunWithOptions(context.Background(), r.root, r.ws, slog.New(slog.NewTextHandler(&logs, nil)), r.deps(), scan.Options{Jobs: 1}); err != nil {
		t.Fatalf("scan over a corrupt cache: %v", err)
	}
	if !strings.Contains(logs.String(), "level=WARN") || !strings.Contains(logs.String(), "scan cache") {
		t.Fatalf("no warning about the corrupt cache:\n%s", logs.String())
	}
	if got := r.mustRun(scan.Options{}); len(got) != 0 {
		t.Fatalf("scan after the cache was rewritten extracted %v, want nothing", got)
	}
}

func TestFreshReplacesTheCache(t *testing.T) {
	r := reuseRig(t)
	r.mustRun(scan.Options{})
	r.mustRun(scan.Options{Fresh: true})
	if got := r.mustRun(scan.Options{}); len(got) != 0 {
		t.Fatalf("scan after --fresh extracted %v, want nothing", got)
	}
}

func TestPartialResultIsNotReused(t *testing.T) {
	r := reuseRig(t)
	r.partial = "acme/b"
	r.mustRun(scan.Options{})
	if got := r.mustRun(scan.Options{}); !reflect.DeepEqual(got, []string{"acme/b"}) {
		t.Fatalf("scan after a partial read of acme/b extracted %v, want [acme/b]", got)
	}
}

func TestRepositoryRemovedFromTheWorkspaceDropsOutOfTheCache(t *testing.T) {
	r := reuseRig(t)
	r.mustRun(scan.Options{})
	r.cfg.Repositories = r.cfg.Repositories[:2]
	r.mustRun(scan.Options{})
	raw, err := os.ReadFile(r.cache())
	if err != nil {
		t.Fatal(err)
	}
	var c struct{ Repositories map[string]json.RawMessage }
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if _, kept := c.Repositories["acme/c"]; kept || len(c.Repositories) != 2 {
		t.Fatalf("cache holds %d Repositories (acme/c kept: %v), want acme/a and acme/b only", len(c.Repositories), kept)
	}
}

func TestReusesOpenTheirRepositoriesInParallel(t *testing.T) {
	for name, interrupt := range map[string]bool{"cache": false, "resumed journal": true} {
		t.Run(name, func(t *testing.T) {
			r := reuseRig(t)
			if interrupt {
				r.interrupted() // acme/a and acme/b are done in the journal
			} else {
				r.mustRun(scan.Options{})
			}
			deps := r.deps()
			open := deps.OpenRepository
			var mu sync.Mutex
			inFlight, peak := 0, 0
			both := make(chan struct{})
			var once sync.Once
			deps.OpenRepository = func(dir string, n domain.RepositoryName, ex []string) (ports.RepositoryView, error) {
				if n != "acme/a" && n != "acme/b" { // the two Repositories reused in either case
					return open(dir, n, ex)
				}
				mu.Lock()
				inFlight++
				peak = max(peak, inFlight)
				if inFlight == 2 {
					once.Do(func() { close(both) })
				}
				mu.Unlock()
				select {
				case <-both:
				case <-time.After(2 * time.Second):
				}
				mu.Lock()
				inFlight--
				mu.Unlock()
				return open(dir, n, ex)
			}
			deps.Extractors = func([]domain.ConventionRule) []ports.Extractor { return nil }
			if _, err := scan.RunWithOptions(context.Background(), r.root, r.ws, slog.Default(), deps, scan.Options{Jobs: 2, Resume: interrupt}); err != nil {
				t.Fatalf("scan: %v", err)
			}
			if peak < 2 {
				t.Fatal("reused Repositories were opened one at a time")
			}
		})
	}
}

func TestResumeUnderANewVersionDoesNotCacheTheOldVersionsResults(t *testing.T) {
	r := reuseRig(t)
	r.interrupted() // acme/a and acme/b are done in the journal under v1.0.0
	r.version = "v2.0.0"
	r.mustRun(scan.Options{Resume: true})
	if got := r.mustRun(scan.Options{}); !reflect.DeepEqual(got, []string{"acme/a", "acme/b"}) {
		t.Fatalf("scan after a --resume under a new version extracted %v, want the Repositories the old version scanned", got)
	}
}

func TestMovingTheMapFolderIntoACloneScansThatRepositoryAgain(t *testing.T) {
	r := reuseRig(t)
	r.mustRun(scan.Options{})
	r.ws = filepath.Join(r.root, repoName(t, "acme/a").Folder(), "map")
	if err := os.MkdirAll(r.ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := r.mustRun(scan.Options{}); !reflect.DeepEqual(got, []string{"acme/a"}) {
		t.Fatalf("scan with the Map folder moved into acme/a extracted %v, want [acme/a]", got)
	}
}
