package enrich

import (
	"fmt"
	"io"
	"time"

	"github.com/rcmendes/atlas/internal/runjournal"
)

// Status prints a progress snapshot of the active Enrichment run of the Workspace in ws: how many Units are
// pending, claimed, done and failed, as plain text. A Work item whose Lease has expired counts as pending. With
// no Run journal it says no run is active; a leftover journal that is not active prints its counts and says so.
func Status(ws string, stdout io.Writer) error {
	j, err := readJournal(ws)
	if err != nil {
		return err
	}
	if j == nil {
		fmt.Fprintln(stdout, "no run is active")
		return nil
	}
	now := time.Now()
	active := j.ActiveAt(now)
	// An expired Lease returns its Work item to the queue; apply that to this read copy only, never saved.
	j.ExpireLeases(now)
	var pending, claimed, done, failed int
	for _, it := range j.Items {
		switch it.Status {
		case runjournal.Pending:
			pending++
		case runjournal.InProgress:
			claimed++
		case runjournal.Done:
			done++
		case runjournal.Failed:
			failed++
		}
	}
	fmt.Fprintf(stdout, "pending: %d\nclaimed: %d\ndone: %d\nfailed: %d\n", pending, claimed, done, failed)
	switch {
	case active:
	case j.Agent:
		// --resume is API mode's: an Agent mode journal is continued by claiming again.
		fmt.Fprintln(stdout, "no run is active: the Run journal is unfinished; continue it with atlas enrich claim, try the failed Units again with atlas enrich claim --retry-failed, or discard it with atlas enrich --fresh")
	default:
		fmt.Fprintln(stdout, "no run is active: the Run journal is unfinished; resume it with --resume or discard it with --fresh")
	}
	return nil
}
