package cli

import "github.com/rcmendes/atlas/internal/scan"

// scanProgress turns the Work item events of a scan into steps of the display. A resumed scan's Run journal
// keeps the attempts of earlier runs, so the display counts them too: a Work item's retries are its journal
// attempts minus one, and a failed line names the journal's attempts.
func scanProgress(p *progress) func(scan.Event) {
	return func(e scan.Event) {
		item := string(e.Repository)
		switch e.Kind {
		case scan.Queued:
			p.Queued(e.Total)
		case scan.Started:
			if e.Prior > 0 {
				// This run's first attempt is itself another try of the item.
				p.Carry(e.Prior)
			}
			p.Started(item)
		case scan.Retried:
			p.Retried(item, e.Prior+e.Attempt-1, e.Reason)
		case scan.Reused:
			p.Carry(max(e.Prior-1, 0))
			p.Reused(item)
		case scan.Finished:
			p.Finished(item)
		case scan.Failed:
			p.Failed(item, e.Prior+e.Attempt, e.Reason)
		}
	}
}
