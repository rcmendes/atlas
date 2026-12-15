package cli

import "github.com/rcmendes/atlas/internal/scan"

// scanProgress turns the Work item events of a scan into steps of the display.
func scanProgress(p *progress) func(scan.Event) {
	return func(e scan.Event) {
		item := string(e.Repository)
		switch e.Kind {
		case scan.Queued:
			p.Queued(e.Total)
		case scan.Started:
			p.Started(item)
		case scan.Retried:
			p.Retried(item, e.Attempt-1, e.Reason)
		case scan.Reused:
			p.Reused(item)
		case scan.Finished:
			p.Finished(item)
		case scan.Failed:
			p.Failed(item, e.Attempt, e.Reason)
		}
	}
}
