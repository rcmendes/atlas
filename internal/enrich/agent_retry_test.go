package enrich_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/enrich"
)

// A Unit failed for good must not come back within the same claim loop (it would never end), yet a later
// run can put it back in the queue on request: claim --retry-failed.
func TestAClaimLoopEndsOnAPermanentlyFailedUnitAndRetryFailedHandsItBack(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	clk := newClock()
	first := claim(t, ws, clk.opts())
	var out bytes.Buffer
	if err := enrich.Fail(ws, domainKey(first.Unit.Key), first.Lease.Token, "model refused", false, clk.opts(), &out, quiet); err != nil {
		t.Fatal(err)
	}
	var out2, errb bytes.Buffer
	if err := enrich.Claim(ws, clk.opts(), &out2, &errb, quiet); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errb.String(), "claim --retry-failed") {
		t.Errorf("claim with a failed Unit said %q, want a hint at claim --retry-failed", errb.String())
	}
	again := claim(t, ws, clk.opts())
	if again.Unit != nil || len(again.Failed) != 1 || again.Failed[0].Unit != "acme/a" {
		t.Fatalf("claim after a permanent failure = %+v, want no Unit and the failure listed (the loop must end)", again)
	}
	retry := clk.opts()
	retry.RetryFailed = true
	back := claim(t, ws, retry)
	if back.Unit == nil || back.Unit.Key != "acme/a" || back.Lease == nil {
		t.Fatalf("claim --retry-failed = %+v, want acme/a claimed again", back)
	}
	if len(back.Failed) != 0 {
		t.Errorf("claim --retry-failed still lists failures %+v for the Unit it handed out", back.Failed)
	}
}

// claim --all / --unit queue Units whose Unit profile is current when the Agent journal is created.
func TestClaimWithASelectionQueuesCurrentUnitsWhenItCreatesTheJournal(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "current/a", "current/b")
	o := newClock().opts()
	o.Selection = enrich.Selection{Units: []domain.UnitKey{"current/b"}}
	got := claim(t, ws, o)
	if got.Unit == nil || got.Unit.Key != "current/b" {
		t.Fatalf("claim --unit current/b = %+v, want current/b claimed", got)
	}
	// The queue holds that Unit only; the other current Unit is not queued.
	if rest := claim(t, ws, newClock().opts()); rest.Unit != nil {
		t.Errorf("a later plain claim returned %s, want nothing more pending", rest.Unit.Key)
	}
	for _, it := range journalItems(t, ws) {
		if it.Name != "current/b" {
			t.Errorf("Work item %s queued, want only current/b", it.Name)
		}
	}
}

func TestClaimWithAllQueuesEveryUnitWithoutADescriptorProfile(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "current/a", "current/b", "descriptor/c")
	o := newClock().opts()
	o.Selection = enrich.Selection{All: true}
	claim(t, ws, o)
	if n := len(journalItems(t, ws)); n != 2 {
		t.Errorf("Work items after claim --all = %d, want 2 (the Descriptor-stated Unit is never queued)", n)
	}
}

// Choosing Units applies when a run starts. An agent Run journal that already exists keeps its queue, so a
// claim naming other Units is refused with the way out.
func TestClaimWithASelectionIsRefusedWhileAnAgentJournalExists(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a", "current/b")
	claim(t, ws, newClock().opts())
	o := newClock().opts()
	o.Selection = enrich.Selection{All: true}
	var out, errb bytes.Buffer
	err := enrich.Claim(ws, o, &out, &errb, quiet)
	if err == nil || !strings.Contains(err.Error(), "--all and --unit") || !strings.Contains(err.Error(), "atlas enrich --fresh") {
		t.Fatalf("claim --all over an existing agent Run journal = %v, want a refusal saying how to discard it", err)
	}
	if out.Len() != 0 {
		t.Errorf("a refused claim printed %q, want nothing", out.String())
	}
}

func TestClaimWithAnUnknownUnitIsRefused(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	o := newClock().opts()
	o.Selection = enrich.Selection{Units: []domain.UnitKey{"acme/nope"}}
	var out, errb bytes.Buffer
	if err := enrich.Claim(ws, o, &out, &errb, quiet); err == nil || !strings.Contains(err.Error(), "unknown unit") {
		t.Errorf("claim --unit acme/nope = %v, want an unknown unit error", err)
	}
}

// Status of an unfinished Agent journal points at what works for it, not at --resume (API mode only).
func TestStatusOfAnUnfinishedAgentJournalPointsAtClaimAndFresh(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a")
	clk := newClock()
	c := claim(t, ws, clk.opts())
	var out bytes.Buffer
	if err := enrich.Fail(ws, domainKey(c.Unit.Key), c.Lease.Token, "model refused", false, clk.opts(), &out, quiet); err != nil {
		t.Fatal(err)
	}
	var status bytes.Buffer
	if err := enrich.Status(ws, &status); err != nil {
		t.Fatal(err)
	}
	got := status.String()
	if strings.Contains(got, "--resume") || !strings.Contains(got, "enrich claim --retry-failed") || !strings.Contains(got, "enrich --fresh") {
		t.Errorf("status of an unfinished agent journal = %q, want hints at claim --retry-failed and enrich --fresh and no --resume", got)
	}
}
