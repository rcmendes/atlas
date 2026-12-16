package scan

import (
	"context"
	"testing"
)

// A select picks at random among ready cases, so a worker waiting on the queue must not win over a stop
// that is already closed. The queue here always has room, so every send is ready.
func TestHandOutStartsNoItemOnceStopIsClosed(t *testing.T) {
	const items = 50
	// Each round hands out with a stop that was closed before the first item; the old code sent an item
	// with probability 1/2 in each round, so 40 rounds leave a miss chance of 2^-40.
	for round := range 40 {
		queue := make(chan int, items)
		stop := make(chan struct{})
		close(stop)
		handOut(context.Background(), stop, items, queue)
		if got := len(queue); got != 0 {
			t.Fatalf("round %d: handOut sent %d items after stop was closed, want 0", round, got)
		}
	}
}
