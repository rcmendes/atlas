package enrich_test

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/enrich"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// startScan leaves the Run journal of a scan of ws that a running process owns, as a scan in flight does.
func startScan(t *testing.T, ws string) {
	t.Helper()
	path, err := runjournal.Path(ws, "scan")
	if err != nil {
		t.Fatal(err)
	}
	j := runjournal.New(path, "scan", ws, []string{"acme/orders"})
	j.Claim()
	if err := j.Save(); err != nil {
		t.Fatal(err)
	}
}

// Two runs never write one Map: an API run is refused while a scan of the Workspace is active, before it
// writes anything.
func TestAPIRunIsRefusedWhileAScanIsActive(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	startScan(t, ws)
	called := false
	p := providerFunc(func(context.Context, []byte) ([]byte, error) { called = true; return []byte(profileReply), nil })
	err := enrich.Run(context.Background(), ws, enrich.Selection{}, provide(p), enrich.Options{}, &bytes.Buffer{}, &bytes.Buffer{}, quiet)
	if err == nil || !strings.Contains(err.Error(), "scan") {
		t.Fatalf("enrich.Run during a scan = %v, want a refusal naming the scan", err)
	}
	if called {
		t.Errorf("the provider was asked for a profile while a scan was active")
	}
	path, perr := runjournal.Path(ws, "enrich")
	if perr != nil {
		t.Fatal(perr)
	}
	if fileExists(path) {
		t.Errorf("a refused API run still created an Enrichment Run journal")
	}
}

// A tokenless apply writes the Map too, so it waits for the scan as well.
func TestTokenlessApplyIsRefusedWhileAScanIsActive(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	startScan(t, ws)
	err := enrich.Apply(ws, domainKey("acme/a"), strings.NewReader(profileReply), quiet)
	if err == nil || !strings.Contains(err.Error(), "scan") {
		t.Fatalf("enrich.Apply during a scan = %v, want a refusal naming the scan", err)
	}
	if got := profiled(t, ws); len(got) != 0 {
		t.Errorf("Units with a profile after a refused apply = %v, want none", got)
	}
}

// The Map lock is the one the scan takes around its Map write: while it is held, an apply waits.
func TestMapLockIsTheOneAnApplyTakes(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	held, release := make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := enrich.WithMapLock(ws, func() error { close(held); <-release; return nil }); err != nil {
			t.Error(err)
		}
	}()
	<-held
	done := make(chan error, 1)
	go func() { done <- enrich.Apply(ws, domainKey("acme/a"), strings.NewReader(profileReply), quiet) }()
	select {
	case err := <-done:
		t.Fatalf("enrich.Apply finished (%v) while the Map lock was held, want it to wait", err)
	case <-time.After(150 * time.Millisecond):
	}
	close(release)
	if err := <-done; err != nil {
		t.Errorf("enrich.Apply after the Map lock was released = %v", err)
	}
	wg.Wait()
}
