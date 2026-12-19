package scan

import (
	"context"
	"fmt"
	"runtime"
	"sync"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/retry"
)

// maxDefaultJobs caps the default pool, so a big machine does not open dozens of Repositories at once.
const maxDefaultJobs = 4

// DefaultJobs is the pool size of a scan without --jobs: the smaller of the CPU count and 4.
func DefaultJobs(cpus int) int {
	return max(1, min(cpus, maxDefaultJobs))
}

// poolSize resolves Options.Jobs: 0 is the default for this machine, a negative number is refused.
func poolSize(jobs int) (int, error) {
	switch {
	case jobs < 0:
		return 0, fmt.Errorf("--jobs must be at least 1, got %d", jobs)
	case jobs == 0:
		return DefaultJobs(runtime.NumCPU()), nil
	}
	return jobs, nil
}

// outcome is what one Work item of the scan ended with, kept until the merge reads it in order.
type outcome struct {
	// done is false for a Repository no worker took, because the run was interrupted or failed first.
	done   bool
	reused bool
	// fromJournal marks a result reused from the Run journal, which may come from another Atlas version.
	fromJournal bool
	res         RepositoryScan
	// err stops the whole run: a Run journal that could not be saved.
	err error
	// failure is set when the Repository failed, after its retries or for good; the run goes on without it.
	failure, warning string
	retries          int
}

// scanRepositories takes the Repositories of the Workspace as Work items for a pool of jobs workers
// and returns their outcomes indexed as in workspace.yaml. A worker takes no new item once ctx is
// done or another item failed for good; items already started run to their end.
func scanRepositories(ctx context.Context, in RepositoryInput, journal *scanJournal, cache *scanCache, jobs int) []outcome {
	names := in.Config.Repositories
	outs := make([]outcome, len(names))
	queue := make(chan int)
	stop := make(chan struct{})
	var stopOnce sync.Once
	var wg sync.WaitGroup
	for range min(jobs, max(len(names), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				outs[i] = scanOne(ctx, in, journal, cache, names[i])
				if outs[i].err != nil {
					stopOnce.Do(func() { close(stop) })
				}
			}
		}()
	}
	handOut(ctx, stop, len(names), queue)
	close(queue)
	wg.Wait()
	return outs
}

// handOut sends the indexes 0..count-1 on queue in order, and returns early once ctx is done or stop is
// closed. Only the caller's goroutine sends on queue, and it closes it after handOut returns.
func handOut(ctx context.Context, stop <-chan struct{}, count int, queue chan<- int) {
dispatch:
	for i := range count {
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
}

// scanOne runs one Repository's Work item: it reuses a result saved in the Run journal or the scan cache when
// one still applies, else it scans the Repository with the retry policy and records the outcome in the Run journal.
// A result reused from the cache is not recorded: a --resume finds it in the cache again.
func scanOne(ctx context.Context, in RepositoryInput, journal *scanJournal, cache *scanCache, name domain.RepositoryName) outcome {
	log, deps := in.Log, in.Deps
	prior := journal.attempts(name)
	res, reused := journal.saved(in, name)
	fromJournal := reused
	if reused {
		// Retries made by the run that saved this result are not this run's.
		res.Summary.Retries = 0
	} else {
		res, reused = cache.reuse(ctx, in, name)
	}
	if reused {
		in.Deps.emit(Event{Kind: Reused, Repository: name, Prior: prior})
		return outcome{done: true, reused: true, fromJournal: fromJournal, res: res}
	}
	if err := journal.begin(name); err != nil {
		return outcome{err: err}
	}
	deps.emit(Event{Kind: Started, Repository: name, Prior: prior})
	attempt := 0
	var lastErr error
	retries, scanErr := deps.Retry.Do(ctx, func() error {
		attempt++
		if attempt > 1 {
			deps.emit(Event{Kind: Retried, Repository: name, Attempt: attempt, Reason: lastErr.Error(), Prior: prior})
		}
		var err error
		res, err = ScanRepository(ctx, in, name)
		lastErr = err
		return err
	})
	res.Summary.Retries += retries
	attempts := retries + 1
	if cerr := ctx.Err(); cerr != nil && scanErr != nil {
		return outcome{}
	}
	if scanErr != nil && retry.IsRetryable(scanErr) {
		// A Retryable failure that outlasted its attempts fails this Work item only; the other
		// Repositories are still scanned, so a --resume redoes just this one.
		if jerr := journal.record(name, RepositoryScan{}, attempts, scanErr); jerr != nil {
			return outcome{err: jerr}
		}
		log.Warn("repository failed after its retries", "repository", name, "attempts", attempts, "error", scanErr)
		deps.emit(Event{Kind: Failed, Repository: name, Attempt: attempts, Reason: scanErr.Error(), Prior: prior})
		return outcome{
			done:    true,
			failure: fmt.Sprintf("%s: failed after %d attempts: %v", name, attempts, scanErr),
			warning: fmt.Sprintf("failed after %d attempts: %v", attempts, scanErr),
			retries: retries,
		}
	}
	if scanErr != nil {
		// A permanent failure (an unreadable Descriptor, an Extractor error, no commit history) is recorded at
		// once, as a missing clone is: it fails this Work item only, the other Repositories are still scanned,
		// and the scan ends non-zero listing it. Fixing the cause and running --resume redoes just this one.
		if jerr := journal.record(name, RepositoryScan{}, attempts, scanErr); jerr != nil {
			return outcome{err: jerr}
		}
		log.Warn("repository failed", "repository", name, "attempts", attempts, "error", scanErr)
		deps.emit(Event{Kind: Failed, Repository: name, Attempt: attempts, Reason: scanErr.Error(), Prior: prior})
		return outcome{
			done:    true,
			failure: scanErr.Error() + " (not retried: permanent failure)",
			warning: scanErr.Error() + " (not retried: permanent failure)",
			retries: retries,
		}
	}
	if err := journal.record(name, res, attempts, nil); err != nil {
		return outcome{err: err}
	}
	if res.Problem != "" {
		deps.emit(Event{Kind: Failed, Repository: name, Attempt: attempts, Reason: res.Problem, Prior: prior})
	} else {
		deps.emit(Event{Kind: Finished, Repository: name})
	}
	return outcome{done: true, res: res}
}
