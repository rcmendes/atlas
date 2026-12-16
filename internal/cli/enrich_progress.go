package cli

import "github.com/rcmendes/atlas/internal/enrich"

// enrichProgress turns the Work item events of an Enrichment run into steps of the display. Like a scan, it
// counts the attempts a resumed Unit's Run journal already holds: a Unit's retries are its journal attempts
// minus one, and a failed line names the journal's attempts.
func enrichProgress(p *progress) func(enrich.Event) {
	return func(e enrich.Event) {
		item := string(e.Unit)
		switch e.Kind {
		case enrich.Queued:
			p.Queued(e.Total)
		case enrich.Started:
			if e.Prior > 0 {
				// This run's first attempt is itself another try of the Unit.
				p.Carry(e.Prior)
			}
			p.Started(item)
		case enrich.Retried:
			p.Retried(item, e.Prior+e.Attempt-1, e.Reason)
		case enrich.Reused:
			p.Carry(max(e.Prior-1, 0))
			p.Reused(item)
		case enrich.Finished:
			p.Finished(item)
		case enrich.Failed:
			p.Failed(item, e.Prior+e.Attempt, e.Reason)
		}
	}
}
