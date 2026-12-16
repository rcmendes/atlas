package enrich

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/mapwriter"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/retry"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// DefaultJobs is how many Units API mode enriches at once without --jobs.
const DefaultJobs = 4

// poolSize resolves Options.Jobs: 0 is DefaultJobs, a negative number is refused.
func poolSize(jobs int) (int, error) {
	switch {
	case jobs < 0:
		return 0, fmt.Errorf("--jobs must be at least 1, got %d", jobs)
	case jobs == 0:
		return DefaultJobs, nil
	}
	return jobs, nil
}

// failure is a Unit whose Enrichment failed, kept with the Run journal index so the report keeps queue order.
type failure struct {
	index int
	line  string
}

// runState is what the workers of one Enrichment run share. mu guards every field and the Run journal.
type runState struct {
	ws     string
	j      *runjournal.Journal
	stdout io.Writer
	log    *slog.Logger

	mu       sync.Mutex
	failed   []failure
	wrote    int
	err      error
	panicked any
}

// enrichAll hands the Run journal indexes in todo to a pool of jobs workers, in order. A worker takes no new
// Unit once ctx is done or a Unit stopped the run; Units already started run to their end. A panic in a
// worker (the tests' simulated crash) stops the run and is raised again on the caller's goroutine.
func (r *runState) enrichAll(ctx context.Context, todo []int, jobs int, one func(i int) error) {
	queue := make(chan int)
	stop := make(chan struct{})
	var stopOnce sync.Once
	halt := func() { stopOnce.Do(func() { close(stop) }) }
	var wg sync.WaitGroup
	for range min(jobs, max(len(todo), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if p := recover(); p != nil {
					r.lockedDo(func() {
						if r.panicked == nil {
							r.panicked = p
						}
					})
					halt()
				}
			}()
			for i := range queue {
				if err := one(i); err != nil {
					r.lockedDo(func() {
						if r.err == nil {
							r.err = err
						}
					})
					halt()
				}
			}
		}()
	}
dispatch:
	for _, i := range todo {
		if ctx.Err() != nil {
			break
		}
		// When stop is closed and a worker is idle, select would pick either case at random: look at stop first.
		select {
		case <-stop:
			break dispatch
		default:
		}
		select {
		case queue <- i:
		case <-stop:
			break dispatch
		case <-ctx.Done():
			break dispatch
		}
	}
	close(queue)
	wg.Wait()
}

// enrichOne runs one Unit's Work item: it asks the provider with the retry policy, stores the profile on the
// Map and records the outcome in the Run journal. It returns an error only for a failure that stops the whole run.
func (r *runState) enrichOne(ctx context.Context, i int, m mapwriter.Map, glossary []domain.GlossaryTerm, provider ports.ProfileProvider, opts Options) error {
	var pu pendingUnit
	var queued bool
	var prior int
	err := r.locked(func() error {
		prior = r.j.Items[i].Attempts
		var ok bool
		pu, ok = queuedUnit(m, r.j.Items[i].Name)
		if !ok {
			return nil
		}
		queued = true
		r.j.Items[i].Status = runjournal.InProgress
		return saveJournal(r.ws, r.j)
	})
	if err != nil {
		return err
	}
	if !queued {
		// Nothing to ask the provider for any more: count the Work item as done so the display's total is reached.
		opts.emit(Event{Kind: Reused, Unit: domain.UnitKey(r.j.Items[i].Name), Prior: prior})
		return nil
	}
	in, err := json.Marshal(struct {
		pendingUnit
		Glossary []domain.GlossaryTerm `json:"glossary"`
	}{pu, glossary})
	if err != nil {
		return fmt.Errorf("encode %s for the provider: %w", pu.Key, err)
	}
	// A Retryable failure, a reply that fails the Unit profile schema included, asks the provider again.
	opts.emit(Event{Kind: Started, Unit: pu.Key, Prior: prior})
	attempt := 0
	var lastErr error
	retries, err := opts.Retry.Do(ctx, func() error {
		attempt++
		if attempt > 1 {
			opts.emit(Event{Kind: Retried, Unit: pu.Key, Attempt: attempt, Reason: lastErr.Error(), Prior: prior})
		}
		lastErr = r.profile(ctx, in, pu, provider)
		return lastErr
	})
	return r.locked(func() error {
		if err != nil && ctx.Err() != nil {
			// Left InProgress: the run returns it to the queue once every worker has stopped.
			return nil
		}
		r.j.Items[i].Attempts += retries + 1
		if err != nil {
			r.log.Warn("unit enrichment failed", "unit", pu.Key, "error", err)
			r.failed = append(r.failed, failure{index: i, line: failureLine(pu.Key, err, retries)})
			r.j.Items[i].Status, r.j.Items[i].Reason = runjournal.Failed, err.Error()
			opts.emit(Event{Kind: Failed, Unit: pu.Key, Attempt: retries + 1, Reason: err.Error(), Prior: prior})
		} else {
			r.j.Items[i].Status = runjournal.Done
			r.wrote++
			opts.emit(Event{Kind: Finished, Unit: pu.Key})
			fmt.Fprintln(r.stdout, "enriched", pu.Key)
			r.log.Info("unit enriched", "unit", pu.Key)
		}
		return saveJournal(r.ws, r.j)
	})
}

// failureLine is a failed Unit's line in the end summary: its reason and whether it was tried again. retries
// is how many times the Unit was asked again after its first attempt.
func failureLine(key domain.UnitKey, err error, retries int) string {
	switch {
	case retries == 1:
		return fmt.Sprintf("%s: failed after 2 attempts, retried once: %v", key, err)
	case retries > 1:
		return fmt.Sprintf("%s: failed after %d attempts, retried %d times: %v", key, retries+1, retries, err)
	case retry.IsRetryable(err):
		return fmt.Sprintf("%s: failed on its first attempt, not retried: %v", key, err)
	}
	return fmt.Sprintf("%s: failed on its first attempt, not retried (permanent failure): %v", key, err)
}

// profile asks the provider for one Unit's profile and stores it; a reply that fails the Unit profile schema
// is a Retryable failure.
func (r *runState) profile(ctx context.Context, in []byte, pu pendingUnit, provider ports.ProfileProvider) error {
	raw, err := provider.Profile(ctx, in)
	if err != nil {
		return err
	}
	err = applyUnit(r.ws, pu.Key, bytes.NewReader(raw))
	var invalid *invalidProfileError
	if errors.As(err, &invalid) {
		return retry.Retryable(err)
	}
	return err
}

// locked runs fn holding mu and releases it even when fn panics, so the worker's recovery can take mu.
func (r *runState) locked(fn func() error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return fn()
}

// lockedDo is locked for a step that cannot fail.
func (r *runState) lockedDo(fn func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fn()
}

// unfinished is true when a Unit is still queued or was left in flight, as an interrupt does.
func (r *runState) unfinished() bool {
	for _, it := range r.j.Items {
		if it.Status == runjournal.Pending || it.Status == runjournal.InProgress {
			return true
		}
	}
	return false
}
