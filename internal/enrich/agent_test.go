package enrich_test

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/enrich"
	"github.com/rcmendes/atlas/internal/retry"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// claimed is what `claim` prints on stdout.
type claimed struct {
	Unit *struct {
		Key string `json:"key"`
	} `json:"unit"`
	Lease *struct {
		Token string    `json:"token"`
		Until time.Time `json:"until"`
	} `json:"lease"`
	Failed []struct {
		Unit   string `json:"unit"`
		Reason string `json:"reason"`
	} `json:"failed"`
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *clock { return &clock{t: time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)} }
func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}
func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func (c *clock) opts() enrich.AgentOptions {
	return enrich.AgentOptions{Lease: 10 * time.Minute, Now: c.Now, Retry: retry.Policy{Backoff: time.Minute}}
}

func claim(t *testing.T, ws string, o enrich.AgentOptions) claimed {
	t.Helper()
	var out, errb bytes.Buffer
	if err := enrich.Claim(ws, o, &out, &errb, quiet); err != nil {
		t.Fatalf("enrich.Claim: %v", err)
	}
	var c claimed
	if err := json.Unmarshal(out.Bytes(), &c); err != nil {
		t.Fatalf("claim output is not JSON: %v\n%s", err, out.String())
	}
	return c
}

func TestTwoConcurrentClaimsNeverReturnTheSameUnit(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a", "acme/b", "acme/c", "acme/d", "acme/e", "acme/f")
	clk := newClock()
	var wg sync.WaitGroup
	var mu sync.Mutex
	var got []string
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var out, errb bytes.Buffer
			if err := enrich.Claim(ws, clk.opts(), &out, &errb, quiet); err != nil {
				t.Errorf("enrich.Claim: %v", err)
				return
			}
			var c claimed
			if err := json.Unmarshal(out.Bytes(), &c); err != nil || c.Unit == nil {
				t.Errorf("claim output %q: %v", out.String(), err)
				return
			}
			mu.Lock()
			got = append(got, c.Unit.Key)
			mu.Unlock()
		}()
	}
	wg.Wait()
	slices.Sort(got)
	if want := []string{"acme/a", "acme/b", "acme/c", "acme/d", "acme/e", "acme/f"}; !slices.Equal(got, want) {
		t.Errorf("Units returned by 6 concurrent claims = %v, want each Unit exactly once %v", got, want)
	}
}

func TestClaimWithNothingPendingSaysSoAndSucceeds(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "current/a")
	var out, errb bytes.Buffer
	if err := enrich.Claim(ws, newClock().opts(), &out, &errb, quiet); err != nil {
		t.Fatalf("enrich.Claim with no Unit pending: %v, want success", err)
	}
	if !strings.Contains(errb.String(), "no Unit pending") {
		t.Errorf("stderr = %q, want it to say no Unit is pending", errb.String())
	}
	var c claimed
	if err := json.Unmarshal(out.Bytes(), &c); err != nil || c.Unit != nil {
		t.Errorf("stdout = %q (%v), want JSON with a null unit", out.String(), err)
	}
}

func TestAClaimWhoseLeaseExpiredIsReturnedByTheNextClaim(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	clk := newClock()
	first := claim(t, ws, clk.opts())
	if first.Unit == nil || first.Lease == nil {
		t.Fatalf("first claim = %+v, want a Unit with a Lease", first)
	}
	// While the Lease is unexpired the Unit is not handed out again.
	clk.Advance(9 * time.Minute)
	if again := claim(t, ws, clk.opts()); again.Unit != nil {
		t.Fatalf("claim under an unexpired Lease returned %s, want no Unit", again.Unit.Key)
	}
	clk.Advance(2 * time.Minute)
	second := claim(t, ws, clk.opts())
	if second.Unit == nil || second.Unit.Key != "acme/a" {
		t.Fatalf("claim after the Lease expired = %+v, want acme/a again", second)
	}
	if second.Lease.Token == first.Lease.Token {
		t.Errorf("the new Lease reuses the expired token %q", first.Lease.Token)
	}
}

func TestApplyOfAUnitWithoutTheCallersLeaseIsRejected(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a", "acme/b")
	clk := newClock()
	a := claim(t, ws, clk.opts())
	other := "acme/b"
	if a.Unit.Key == other {
		other = "acme/a"
	}
	cases := map[string]struct{ unit, token string }{
		"no token":          {a.Unit.Key, ""},
		"someone else's":    {a.Unit.Key, "not-the-token"},
		"a Unit never took": {other, a.Lease.Token},
	}
	for name, c := range cases {
		err := enrich.ApplyClaimed(ws, domainKey(c.unit), c.token, clk.Now, strings.NewReader(profileReply), quiet)
		if err == nil || !strings.Contains(err.Error(), "not claimed") {
			t.Errorf("%s: apply error = %v, want it rejected as not claimed", name, err)
		}
	}
	if err := enrich.ApplyClaimed(ws, domainKey(a.Unit.Key), a.Lease.Token, clk.Now, strings.NewReader(profileReply), quiet); err != nil {
		t.Fatalf("apply with the right Lease: %v", err)
	}
}

func TestApplyAfterTheLeaseExpiredIsRejected(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	clk := newClock()
	a := claim(t, ws, clk.opts())
	clk.Advance(11 * time.Minute)
	err := enrich.ApplyClaimed(ws, domainKey(a.Unit.Key), a.Lease.Token, clk.Now, strings.NewReader(profileReply), quiet)
	if err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("apply after expiry: %v, want it rejected as expired", err)
	}
}

func TestLastApplyWithNothingFailedRemovesTheJournal(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	clk := newClock()
	a := claim(t, ws, clk.opts())
	if err := enrich.ApplyClaimed(ws, domainKey(a.Unit.Key), a.Lease.Token, clk.Now, strings.NewReader(profileReply), quiet); err != nil {
		t.Fatal(err)
	}
	path, err := runjournal.Path(ws, "enrich")
	if err != nil {
		t.Fatalf("runjournal.Path: %v", err)
	}
	if _, err := runjournal.Read(path); err == nil {
		t.Errorf("Run journal still exists after the run finished with no failures")
	}
	held, err := enrich.LeaseHeld(ws, clk.Now)
	if err != nil || held {
		t.Errorf("LeaseHeld after the run = %v, %v, want false", held, err)
	}
}

func TestLeaseHeldWhileALeaseIsUnexpired(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	clk := newClock()
	claim(t, ws, clk.opts())
	if held, err := enrich.LeaseHeld(ws, clk.Now); err != nil || !held {
		t.Errorf("LeaseHeld under a live Lease = %v, %v, want true", held, err)
	}
	clk.Advance(11 * time.Minute)
	if held, err := enrich.LeaseHeld(ws, clk.Now); err != nil || held {
		t.Errorf("LeaseHeld after expiry = %v, %v, want false", held, err)
	}
}

func TestFailRecordsTheReasonAndRetriesARetryableFailureUntilTheAttemptsRunOut(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	clk := newClock()
	for attempt := 1; attempt <= 3; attempt++ {
		c := claim(t, ws, clk.opts())
		if c.Unit == nil {
			t.Fatalf("attempt %d: no Unit claimed, want the Unit retried", attempt)
		}
		var out bytes.Buffer
		if err := enrich.Fail(ws, domainKey("acme/a"), c.Lease.Token, "rate limited", true, clk.opts(), &out, quiet); err != nil {
			t.Fatalf("attempt %d: fail: %v", attempt, err)
		}
		if attempt < 3 {
			// The retry waits out its backoff: nothing to claim right away.
			if early := claim(t, ws, clk.opts()); early.Unit != nil {
				t.Fatalf("attempt %d: claimed again before the backoff passed", attempt)
			}
			clk.Advance(5 * time.Minute)
		}
	}
	items := journalItems(t, ws)
	if len(items) != 1 || items[0].Status != runjournal.Failed || items[0].Attempts != 3 || items[0].Reason != "rate limited" {
		t.Fatalf("journal after 3 retryable failures = %+v, want the Unit failed with 3 attempts and the reason", items)
	}
	// The failure is reported by the next claim instead of being retried.
	c := claim(t, ws, clk.opts())
	if c.Unit != nil || len(c.Failed) != 1 || c.Failed[0].Unit != "acme/a" || c.Failed[0].Reason != "rate limited" {
		t.Errorf("claim after the Unit failed = %+v, want no Unit and the failure reported", c)
	}
}

func TestFailPermanentRecordsTheFailureAtOnce(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	clk := newClock()
	c := claim(t, ws, clk.opts())
	if err := enrich.Fail(ws, domainKey("acme/a"), c.Lease.Token, "clone is missing", false, clk.opts(), &bytes.Buffer{}, quiet); err != nil {
		t.Fatal(err)
	}
	items := journalItems(t, ws)
	if items[0].Status != runjournal.Failed || items[0].Attempts != 1 {
		t.Errorf("journal after a permanent failure = %+v, want failed after 1 attempt", items)
	}
}

func TestFailWithoutTheCallersLeaseIsRejected(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	clk := newClock()
	claim(t, ws, clk.opts())
	err := enrich.Fail(ws, domainKey("acme/a"), "wrong", "x", false, clk.opts(), &bytes.Buffer{}, quiet)
	if err == nil || !strings.Contains(err.Error(), "not claimed") {
		t.Errorf("fail with the wrong token: %v, want it rejected as not claimed", err)
	}
}

func TestAnEnrichmentRunIsRefusedWhileALeaseIsUnexpired(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a", "acme/b")
	claim(t, ws, enrich.AgentOptions{Lease: time.Hour})
	err := enrich.Run(t.Context(), ws, enrich.Selection{}, provide(nil), enrich.Options{Fresh: true}, &bytes.Buffer{}, &bytes.Buffer{}, quiet)
	if err == nil || !strings.Contains(err.Error(), "lease") {
		t.Fatalf("enrich.Run under a live Lease: %v, want a refusal naming the lease", err)
	}
}

func domainKey(s string) domain.UnitKey { return domain.UnitKey(s) }
