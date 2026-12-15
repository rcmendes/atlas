package enrich_test

import (
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/enrich"
)

// A panic inside a worker's critical section is raised again on the caller's goroutine; it must not leave the
// run state locked, or the worker's own recovery blocks and the run hangs.
func TestAPIRunReRaisesAPanicInAWorkersCriticalSectionInsteadOfHanging(t *testing.T) {
	got := make(chan any, 1)
	go func() { got <- enrich.EnrichOneWithBrokenJournal(2) }()
	select {
	case raised := <-got:
		if raised == nil {
			t.Fatalf("the pool swallowed the panic, want it raised again")
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("the pool hung after a panic in a critical section")
	}
}
