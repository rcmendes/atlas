package enrich

import (
	"fmt"
	"io"

	"github.com/rcmendes/atlas/internal/runjournal"
)

// Status prints a progress snapshot of the active Enrichment run of the Workspace in ws: how many Units are
// pending, claimed, done and failed, as plain text. With no Run journal it says no run is active.
func Status(ws string, stdout io.Writer) error {
	j, err := readJournal(ws)
	if err != nil {
		return err
	}
	if j == nil {
		fmt.Fprintln(stdout, "no run is active")
		return nil
	}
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
	return nil
}
