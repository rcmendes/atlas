package enrich_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/enrich"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// whileStarting runs fn in a goroutine from inside startJournal's read-modify-save window and waits for it
// to finish, or for a short grace period when it is blocked (by the lock, once the fix holds it). The
// returned func waits for fn to finish for good.
func whileStarting(t *testing.T, fn func()) (wait func()) {
	t.Helper()
	done := make(chan struct{})
	*enrich.AfterJournalRead = func() {
		go func() { defer close(done); fn() }()
		select {
		case <-done:
		case <-time.After(150 * time.Millisecond):
		}
	}
	t.Cleanup(func() { *enrich.AfterJournalRead = func() {} })
	return func() { <-done }
}

// An agent claim that lands while an API run is starting (no journal yet, resuming a takeover, or --fresh)
// must not be erased by the run's own save: an agent and an API run never both proceed.
func TestAPIRunStartRacingAClaimNeverLetsBothProceed(t *testing.T) {
	cases := []struct {
		name string
		opts enrich.Options
		// seed leaves an agent journal whose Lease has already expired.
		seed bool
	}{
		{"no journal yet", enrich.Options{}, false},
		{"resume takes over an agent journal", enrich.Options{Resume: true}, true},
		{"fresh discards an agent journal", enrich.Options{Fresh: true}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ownHome(t)
			ws := workspaceWith(t, "acme/a")
			if c.seed {
				past := &clock{t: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)}
				claim(t, ws, past.opts())
			}
			var claimErr error
			var claimedUnit bool
			wait := whileStarting(t, func() {
				var out, errb bytes.Buffer
				claimErr = enrich.Claim(ws, enrich.AgentOptions{Lease: time.Hour}, &out, &errb, quiet)
				claimedUnit = strings.Contains(out.String(), `"lease"`)
			})
			p := providerFunc(func(context.Context, []byte) ([]byte, error) { return []byte(profileReply), nil })
			runErr := enrich.Run(context.Background(), ws, enrich.Selection{}, provide(p), c.opts, &bytes.Buffer{}, &bytes.Buffer{}, quiet)
			wait()
			if runErr == nil && claimErr == nil && claimedUnit {
				t.Fatalf("the API run and an agent claim both proceeded: the run's save erased the Lease")
			}
		})
	}
}

// Run's per-Unit journal saves take the journal lock and never overwrite a journal another process took
// over meanwhile: the Lease it finds there is kept and the run stops with an error.
func TestAPIRunDoesNotOverwriteAJournalAnAgentTookOver(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a", "acme/b")
	path, err := runjournal.Path(ws, "enrich")
	if err != nil {
		t.Fatal(err)
	}
	p := providerFunc(func(context.Context, []byte) ([]byte, error) {
		taken := runjournal.New(path, "enrich", ws, []string{"acme/a", "acme/b"})
		taken.Agent = true
		taken.Items[1].Status = runjournal.InProgress
		taken.Items[1].Lease = &runjournal.Lease{Token: "agent-token", Until: time.Now().Add(time.Hour)}
		// Written under the journal lock, as a real Claim does: with 2 workers an unlocked write races
		// the run's own check-then-save.
		if err := enrich.WithJournalLock(ws, taken.Save); err != nil {
			t.Error(err)
		}
		return []byte(profileReply), nil
	})
	runErr := enrich.Run(context.Background(), ws, enrich.Selection{}, provide(p), enrich.Options{}, &bytes.Buffer{}, &bytes.Buffer{}, quiet)
	if runErr == nil {
		t.Errorf("enrich.Run succeeded over a journal an agent took over, want an error")
	}
	j, err := runjournal.Read(path)
	if err != nil {
		t.Fatalf("read the journal: %v", err)
	}
	if !j.Agent || j.Items[1].Lease == nil || j.Items[1].Lease.Token != "agent-token" {
		t.Errorf("the agent's journal was overwritten: agent=%v items=%+v", j.Agent, j.Items)
	}
}

// claim refuses while a scan of the Workspace is running, since the scan rewrites the Map the profiles go on.
func TestClaimIsRefusedWhileAScanIsActive(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	path, err := runjournal.Path(ws, "scan")
	if err != nil {
		t.Fatal(err)
	}
	scanJournal := runjournal.New(path, "scan", ws, []string{"acme/orders"})
	scanJournal.Claim()
	if err := scanJournal.Save(); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	err = enrich.Claim(ws, enrich.AgentOptions{}, &out, &errb, quiet)
	if err == nil || !strings.Contains(err.Error(), "scan") {
		t.Fatalf("enrich.Claim during a scan = %v, want a refusal naming the scan", err)
	}
	enrichPath, err := runjournal.Path(ws, "enrich")
	if err != nil {
		t.Fatal(err)
	}
	if fileExists(enrichPath) {
		t.Errorf("a refused claim still created an Enrichment Run journal")
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// The refusal reads as a sentence whoever holds the taken-over journal: an agent's Leases or a process.
func TestAPIRunTakenOverMessageReadsCorrectlyForAnAgentJournal(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a", "acme/b")
	path, err := runjournal.Path(ws, "enrich")
	if err != nil {
		t.Fatal(err)
	}
	p := providerFunc(func(context.Context, []byte) ([]byte, error) {
		taken := runjournal.New(path, "enrich", ws, []string{"acme/a", "acme/b"})
		taken.Agent = true
		taken.Items[1].Status = runjournal.InProgress
		taken.Items[1].Lease = &runjournal.Lease{Token: "agent-token", Until: time.Now().Add(time.Hour)}
		if err := enrich.WithJournalLock(ws, taken.Save); err != nil {
			t.Error(err)
		}
		return []byte(profileReply), nil
	})
	runErr := enrich.Run(context.Background(), ws, enrich.Selection{}, provide(p), enrich.Options{}, &bytes.Buffer{}, &bytes.Buffer{}, quiet)
	if runErr == nil || !strings.HasPrefix(runErr.Error(), "the Run journal was taken over by an agent run while this Enrichment run was going") {
		t.Errorf("enrich.Run over a taken-over journal = %v, want a sentence starting \"the Run journal was taken over by an agent run while ...\"", runErr)
	}
}

func noKey(core.Enrichment) (ports.ProfileProvider, error) {
	return nil, errors.New("environment variable ANTHROPIC_API_KEY is not set")
}

// seedAgentJournal leaves an Agent mode journal with one permanently failed Unit and no live run.
func seedAgentJournal(t *testing.T, ws string) string {
	t.Helper()
	clk := newClock()
	c := claim(t, ws, clk.opts())
	var out bytes.Buffer
	if err := enrich.Fail(ws, domainKey(c.Unit.Key), c.Lease.Token, "model refused", false, clk.opts(), &out, quiet); err != nil {
		t.Fatal(err)
	}
	path, err := runjournal.Path(ws, "enrich")
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// A subscription user has no API key: --fresh must still discard an unfinished Run journal.
func TestFreshDiscardsTheRunJournalWithoutAProvider(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	path := seedAgentJournal(t, ws)
	var errb bytes.Buffer
	err := enrich.Run(context.Background(), ws, enrich.Selection{}, noKey, enrich.Options{Fresh: true}, &bytes.Buffer{}, &errb, quiet)
	if err != nil {
		t.Fatalf("enrich.Run --fresh with no API key = %v, want the journal discarded and no error", err)
	}
	if fileExists(path) {
		t.Errorf("the Run journal still exists after --fresh")
	}
	if !strings.Contains(errb.String(), "discarded the Run journal") {
		t.Errorf("stderr = %q, want it to say the Run journal was discarded", errb.String())
	}
}

func TestFreshWithoutAProviderRefusesWhileAnAgentHoldsALease(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	claim(t, ws, enrich.AgentOptions{Lease: time.Hour})
	err := enrich.Run(context.Background(), ws, enrich.Selection{}, noKey, enrich.Options{Fresh: true}, &bytes.Buffer{}, &bytes.Buffer{}, quiet)
	if err == nil || !strings.Contains(err.Error(), "running") {
		t.Errorf("enrich.Run --fresh over a live Lease = %v, want a refusal", err)
	}
	path, perr := runjournal.Path(ws, "enrich")
	if perr != nil {
		t.Fatal(perr)
	}
	if !fileExists(path) {
		t.Errorf("the journal of a live run was discarded")
	}
}

func TestWithoutAProviderAPlainRunStillFailsAndKeepsTheJournal(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	path := seedAgentJournal(t, ws)
	err := enrich.Run(context.Background(), ws, enrich.Selection{}, noKey, enrich.Options{}, &bytes.Buffer{}, &bytes.Buffer{}, quiet)
	if err == nil || !strings.Contains(err.Error(), "ANTHROPIC_API_KEY") {
		t.Errorf("enrich.Run with no API key = %v, want the missing key", err)
	}
	if !fileExists(path) {
		t.Errorf("a plain run with no provider discarded the Run journal")
	}
}
