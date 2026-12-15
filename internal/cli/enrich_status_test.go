package cli

import (
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/runjournal"
)

func TestEnrichStatusPrintsTheCountOfEachStatus(t *testing.T) {
	ws := scannedWS(t)
	path, err := runjournal.Path(ws, "enrich")
	if err != nil {
		t.Fatalf("runjournal.Path(%q, enrich): %v", ws, err)
	}
	j := runjournal.New(path, "enrich", ws, []string{"a", "b", "c", "d"})
	j.Items[1].Status = runjournal.InProgress
	j.Items[2].Status = runjournal.Done
	j.Items[3].Status = runjournal.Failed
	if err := j.Save(); err != nil {
		t.Fatalf("save the Run journal: %v", err)
	}

	code, out, errs := agentRun(t, ws, "", "status")
	if code != 0 {
		t.Fatalf("atlas enrich status: exit %d, want 0:\n%s%s", code, out, errs)
	}
	for _, want := range []string{"pending: 1", "claimed: 1", "done: 1", "failed: 1"} {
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
