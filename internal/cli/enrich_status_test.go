package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/runjournal"
)

// statusJournal saves a four-item Run journal for ws: a is pending, b is in progress with a Lease that ends
// at leaseUntil, c is done and d is failed.
func statusJournal(t *testing.T, ws string, leaseUntil time.Time) {
	t.Helper()
	path, err := runjournal.Path(ws, "enrich")
	if err != nil {
		t.Fatalf("runjournal.Path(%q, enrich): %v", ws, err)
	}
	j := runjournal.New(path, "enrich", ws, []string{"a", "b", "c", "d"})
	j.Items[1].Status = runjournal.InProgress
	j.Items[1].Lease = &runjournal.Lease{Token: "t", Until: leaseUntil}
	j.Items[2].Status = runjournal.Done
	j.Items[3].Status = runjournal.Failed
	if err := j.Save(); err != nil {
		t.Fatalf("save the Run journal: %v", err)
	}
}

func TestEnrichStatusPrintsTheCountOfEachStatus(t *testing.T) {
	ws := scannedWS(t)
	statusJournal(t, ws, time.Now().Add(time.Hour))

	code, out, errs := agentRun(t, ws, "", "status")
	if code != 0 {
		t.Fatalf("atlas enrich status: exit %d, want 0:\n%s%s", code, out, errs)
	}
	for _, want := range []string{"pending: 1", "claimed: 1", "done: 1", "failed: 1"} {
		if !strings.Contains(out, want) {
			t.Errorf("atlas enrich status printed %q, want it to contain %q", out, want)
		}
	}
	if strings.Contains(out, "unfinished") {
		t.Errorf("atlas enrich status of an active run printed %q, want no unfinished-journal line", out)
	}
}

func TestEnrichStatusCountsAnExpiredLeaseAsPending(t *testing.T) {
	ws := scannedWS(t)
	statusJournal(t, ws, time.Now().Add(-time.Hour))

	code, out, errs := agentRun(t, ws, "", "status")
	if code != 0 {
		t.Fatalf("atlas enrich status: exit %d, want 0:\n%s%s", code, out, errs)
	}
	for _, want := range []string{"pending: 2", "claimed: 0", "done: 1", "failed: 1"} {
		if !strings.Contains(out, want) {
			t.Errorf("atlas enrich status printed %q, want it to contain %q", out, want)
		}
	}
}

func TestEnrichStatusOfALeftoverJournalSaysNoRunIsActiveAndItIsUnfinished(t *testing.T) {
	ws := scannedWS(t)
	statusJournal(t, ws, time.Now().Add(-time.Hour))

	code, out, errs := agentRun(t, ws, "", "status")
	if code != 0 {
		t.Fatalf("atlas enrich status: exit %d, want 0:\n%s%s", code, out, errs)
	}
	for _, want := range []string{"pending: 2", "no run is active", "unfinished", "--resume", "--fresh"} {
		if !strings.Contains(out, want) {
			t.Errorf("atlas enrich status printed %q, want it to contain %q", out, want)
		}
	}
}

func TestEnrichStatusWithNoJournalSaysNoRunIsActive(t *testing.T) {
	ws := scannedWS(t)

	code, out, errs := agentRun(t, ws, "", "status")
	if code != 0 {
		t.Fatalf("atlas enrich status with no journal: exit %d, want 0:\n%s%s", code, out, errs)
	}
	if !strings.Contains(out, "no run is active") {
		t.Errorf("atlas enrich status with no journal printed %q, want it to say no run is active", out)
	}
}
