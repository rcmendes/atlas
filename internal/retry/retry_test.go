package retry_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/retry"
)

// recordingWait is a Policy.Wait that sleeps for no time and remembers each requested delay.
type recordingWait struct{ waits []time.Duration }

func (r *recordingWait) wait(_ context.Context, d time.Duration) error {
	r.waits = append(r.waits, d)
	return nil
}

var errBusy = errors.New("repository is busy")

func TestDoRetriesARetryableFailureWithDoublingBackoffUntilItSucceeds(t *testing.T) {
	w := &recordingWait{}
	p := retry.Policy{Wait: w.wait}
	calls := 0
	retries, err := p.Do(context.Background(), func() error {
		calls++
		if calls < 3 {
			return retry.Retryable(errBusy)
		}
		return nil
	})
	if err != nil || retries != 2 || calls != 3 {
		t.Fatalf("Do() = retries %d, err %v after %d calls, want 2 retries, nil, 3 calls", retries, err, calls)
	}
	if want := []time.Duration{time.Second, 2 * time.Second}; !reflect.DeepEqual(w.waits, want) {
		t.Errorf("backoff waits = %v, want %v", w.waits, want)
	}
}

func TestDoStopsAfterThreeAttemptsAndReturnsTheLastFailure(t *testing.T) {
	w := &recordingWait{}
	p := retry.Policy{Wait: w.wait}
	calls := 0
	retries, err := p.Do(context.Background(), func() error {
		calls++
		return retry.Retryable(errBusy)
	})
	if !errors.Is(err, errBusy) || calls != 3 || retries != 2 {
		t.Fatalf("Do() = retries %d, err %v after %d calls, want 3 calls, 2 retries and the busy error", retries, err, calls)
	}
}

func TestDoAttemptsAPermanentFailureOnce(t *testing.T) {
	w := &recordingWait{}
	p := retry.Policy{Wait: w.wait}
	calls := 0
	retries, err := p.Do(context.Background(), func() error {
		calls++
		return errBusy
	})
	if !errors.Is(err, errBusy) || calls != 1 || retries != 0 || len(w.waits) != 0 {
		t.Fatalf("Do() = retries %d, err %v after %d calls and waits %v, want 1 call, no retry, no wait", retries, err, calls, w.waits)
	}
}

func TestDoHonoursRetryAfterInPlaceOfTheBackoff(t *testing.T) {
	w := &recordingWait{}
	p := retry.Policy{Wait: w.wait}
	calls := 0
	_, err := p.Do(context.Background(), func() error {
		calls++
		if calls == 1 {
			return retry.RetryableAfter(errBusy, 7*time.Second)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Do() error = %v, want nil", err)
	}
	if want := []time.Duration{7 * time.Second}; !reflect.DeepEqual(w.waits, want) {
		t.Errorf("waits = %v, want the Retry-After %v", w.waits, want)
	}
}

func TestDoGivesUpWhenRetryAfterExceedsTheLongestWait(t *testing.T) {
	w := &recordingWait{}
	p := retry.Policy{Wait: w.wait, MaxWait: 10 * time.Second}
	calls := 0
	retries, err := p.Do(context.Background(), func() error {
		calls++
		return retry.RetryableAfter(errBusy, time.Hour)
	})
	if !errors.Is(err, errBusy) || calls != 1 || retries != 0 || len(w.waits) != 0 {
		t.Fatalf("Do() = retries %d, err %v after %d calls and waits %v, want it to give up at once without waiting", retries, err, calls, w.waits)
	}
}

func TestDoDoesNotSleepThroughABackoffWhenTheContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	p := retry.Policy{Backoff: time.Hour, MaxWait: 2 * time.Hour}
	calls := 0
	retries, err := p.Do(ctx, func() error {
		calls++
		cancel()
		return retry.Retryable(errBusy)
	})
	if !errors.Is(err, context.Canceled) || calls != 1 || retries != 0 {
		t.Fatalf("Do() = retries %d, err %v after %d calls, want context.Canceled after 1 call without sleeping the hour", retries, err, calls)
	}
}

func TestDoDoesNotStartAnAttemptOnACancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	_, err := retry.Policy{}.Do(ctx, func() error {
		calls++
		return nil
	})
	if !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatalf("Do() = err %v after %d calls, want context.Canceled with no call", err, calls)
	}
}

func TestIsRetryableSeesThroughWrapping(t *testing.T) {
	wrapped := errors.Join(errors.New("context"), retry.Retryable(errBusy))
	if !retry.IsRetryable(wrapped) {
		t.Error("IsRetryable(wrapped retryable) = false, want true")
	}
	if retry.IsRetryable(errBusy) {
		t.Error("IsRetryable(plain error) = true, want false")
	}
	if retry.Retryable(nil) != nil {
		t.Error("Retryable(nil) != nil, want nil")
	}
}
