package cli_test

import (
	"strings"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/cli"
	enrichuc "github.com/rcmendes/atlas/internal/enrich"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// Scan and Enrichment refuse each other: while an API Enrichment process owns its Run journal (no agent
// Lease at all), atlas scan stops before it touches the Map or keeps a Run journal of its own.
func TestScanIsRefusedWhileAnEnrichmentProcessIsRunning(t *testing.T) {
	ownJournals(t)
	root, ws, _ := fixture(t)
	path, err := runjournal.Path(ws, "enrich")
	if err != nil {
		t.Fatal(err)
	}
	api := runjournal.New(path, "enrich", ws, []string{"acme/orders"})
	api.Claim()
	if err := api.Save(); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := scanCLI(root, ws)
	if code == 0 || !strings.Contains(errOut, "an Enrichment run of this Workspace is active") {
		t.Fatalf("scan next to a running Enrichment: exit %d, want a refusal naming the Enrichment run:\n%s", code, errOut)
	}
	if got := journals(t); len(got) != 0 {
		t.Errorf("Run journals after a refused scan = %v, want none", got)
	}
}

// The scan's Map write waits for an Enrichment apply in flight: the composition root hands the scan the lock
// an apply takes.
func TestScanMapWriteTakesTheLockAnApplyTakes(t *testing.T) {
	ownJournals(t)
	_, ws, _ := fixture(t)
	held, release := make(chan struct{}), make(chan struct{})
	go func() {
		if err := enrichuc.WithMapLock(ws, func() error { close(held); <-release; return nil }); err != nil {
			t.Error(err)
		}
	}()
	<-held
	deps := cli.ScanDeps()
	if deps.WithMapLock == nil {
		t.Fatal("the scan has no Map lock wired")
	}
	entered := make(chan struct{})
	go func() {
		if err := deps.WithMapLock(ws, func() error { close(entered); return nil }); err != nil {
			t.Error(err)
		}
	}()
	select {
	case <-entered:
		t.Fatal("the scan's Map write ran while an apply held the Map lock")
	case <-time.After(150 * time.Millisecond):
	}
	close(release)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the scan's Map write did not run after the Map lock was released")
	}
}
