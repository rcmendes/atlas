package enrich

import (
	"context"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/mapwriter"
	"github.com/rcmendes/atlas/internal/retry"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// AfterJournalRead is the test seam startJournal calls once it has read the Run journal and before it saves
// its own: a test runs a competing writer there to force the interleaving.
var AfterJournalRead = &afterJournalRead

// EnrichOneWithBrokenJournal runs the pool over a Run journal that has no item for the index it is handed, so
// enrichOne panics inside its first critical section. It returns whatever the pool re-raises.
func EnrichOneWithBrokenJournal(jobs int) (raised any) {
	defer func() { raised = recover() }()
	r := &runState{j: runjournal.New("", "enrich", "", nil)}
	r.enrichAll(context.Background(), []int{0}, jobs, func(i int) error {
		return r.enrichOne(context.Background(), i, mapwriter.Map{}, []domain.GlossaryTerm(nil), nil, retry.Policy{})
	})
	if r.panicked != nil {
		panic(r.panicked)
	}
	return nil
}
