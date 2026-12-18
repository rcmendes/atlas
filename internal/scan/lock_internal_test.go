package scan

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/enrich"
	"github.com/rcmendes/atlas/internal/mapwriter"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/runjournal"
	"github.com/rcmendes/atlas/internal/testutil"
)

// A claim that lands between the scan's lease check and its journal save must not leave both running: the
// check and the save are one step under the enrich-journal lock.
func TestScanStartRacingAClaimNeverLetsBothProceed(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "workspace.yaml"), []byte(testutil.ProfileYAML("git@github.com:acme/orders.git")), 0o644); err != nil {
		t.Fatal(err)
	}
	unit := core.MapUnit{Key: "acme/a", DisplayName: "a", Kind: "service", Repository: "acme/orders"}
	if err := mapwriter.Write(ws, nil, []core.MapUnit{unit}, nil); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	var claimErr error
	var claimedUnit bool
	afterLeaseCheck = func() {
		go func() {
			defer close(done)
			var out, errb bytes.Buffer
			claimErr = enrich.Claim(ws, enrich.AgentOptions{Lease: time.Hour}, &out, &errb, slog.New(slog.NewTextHandler(io.Discard, nil)))
			claimedUnit = strings.Contains(out.String(), `"lease"`)
		}()
		select {
		case <-done:
		case <-time.After(150 * time.Millisecond):
		}
	}
	t.Cleanup(func() { afterLeaseCheck = func() {} })

	deps := Deps{
		JournalPath:      func(dir string) (string, error) { return runjournal.Path(dir, "scan") },
		EnrichmentActive: func(dir string) (string, error) { return enrich.Active(dir, time.Now) },
		WithJournalLock:  enrich.WithJournalLock,
	}
	_, scanErr := startJournal(ws, core.Workspace{Repositories: []domain.RepositoryName{"acme/orders"}}, deps, Options{})
	<-done
	if scanErr == nil && claimErr == nil && claimedUnit {
		t.Fatal("the scan and an agent claim both proceeded")
	}
}

// A running Enrichment process, with no agent Lease at all, makes a scan wait too: two runs never write one Map.
func TestScanStartIsRefusedWhileAnAPIEnrichmentProcessIsRunning(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ws := t.TempDir()
	path, err := runjournal.Path(ws, "enrich")
	if err != nil {
		t.Fatal(err)
	}
	api := runjournal.New(path, "enrich", ws, []string{"acme/a"})
	api.Claim()
	if err := api.Save(); err != nil {
		t.Fatal(err)
	}
	deps := Deps{
		JournalPath:      func(dir string) (string, error) { return runjournal.Path(dir, "scan") },
		EnrichmentActive: func(dir string) (string, error) { return enrich.Active(dir, time.Now) },
		WithJournalLock:  enrich.WithJournalLock,
	}
	_, scanErr := startJournal(ws, core.Workspace{Repositories: []domain.RepositoryName{"acme/orders"}}, deps, Options{})
	if scanErr == nil || !strings.Contains(scanErr.Error(), "Enrichment run") || !strings.Contains(scanErr.Error(), "process") {
		t.Fatalf("scan start next to a running Enrichment process = %v, want a refusal naming the Enrichment run and its process", scanErr)
	}
	scanPath, perr := runjournal.Path(ws, "scan")
	if perr != nil {
		t.Fatal(perr)
	}
	if _, err := os.Stat(scanPath); err == nil {
		t.Errorf("a refused scan still created its Run journal")
	}
}

// The scan writes the Map holding the lock an apply takes, so the two can never interleave.
func TestScanWritesTheMapHoldingTheMapLock(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root, ws := t.TempDir(), t.TempDir()
	inLock, wroteInLock := false, false
	deps := Deps{
		LoadWorkspace: func(string) (core.Workspace, error) { return core.Workspace{}, nil },
		Extractors:    func([]domain.ConventionRule) []ports.Extractor { return nil },
		ReadPrevious:  func(string) []core.MapUnit { return nil },
		WithMapLock: func(_ string, fn func() error) error {
			inLock = true
			defer func() { inLock = false }()
			return fn()
		},
		WriteMap: func(string, []core.Repository, []core.MapUnit, *core.History) error {
			wroteInLock = inLock
			return nil
		},
	}
	if _, err := RunWithOptions(context.Background(), root, ws, slog.New(slog.NewTextHandler(io.Discard, nil)), deps, Options{}); err != nil {
		t.Fatal(err)
	}
	if !wroteInLock {
		t.Errorf("WriteMap ran outside deps.WithMapLock, want the Map written under the Map lock")
	}
}
