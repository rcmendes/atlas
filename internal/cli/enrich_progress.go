package cli

import "github.com/rcmendes/atlas/internal/enrich"

// enrichProgress turns the Work item events of an Enrichment run into steps of the display.
func enrichProgress(p *progress) func(enrich.Event) {
	return func(e enrich.Event) {
		item := string(e.Unit)
		switch e.Kind {
		case enrich.Queued:
			p.Queued(e.Total)
		case enrich.Started:
			p.Started(item)
		case enrich.Retried:
			p.Retried(item, e.Attempt-1, e.Reason)
		case enrich.Finished:
			p.Finished(item)
		case enrich.Failed:
			p.Failed(item, e.Attempt, e.Reason)
		}
	}
}
