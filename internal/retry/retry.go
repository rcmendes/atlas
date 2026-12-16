// Package retry is the retry policy shared by every run that processes Work items: a Work item that fails
// with a Retryable failure is attempted up to 3 times with backoff; any other failure is attempted once.
package retry

import (
	"context"
	"errors"
	"time"
)

// retryableError marks a failure as a Retryable failure, optionally with the delay the server asked for.
type retryableError struct {
	err   error
	after time.Duration
}

func (e *retryableError) Error() string { return e.err.Error() }
func (e *retryableError) Unwrap() error { return e.err }

// Retryable marks err as a Retryable failure; a nil err stays nil.
func Retryable(err error) error {
	if err == nil {
		return nil
	}
	return &retryableError{err: err}
}

// RetryableAfter marks err as a Retryable failure that should not be tried again before after has passed,
// as a Retry-After header says.
func RetryableAfter(err error, after time.Duration) error {
	if err == nil {
		return nil
	}
	return &retryableError{err: err, after: after}
}

// IsRetryable reports whether err, or an error it wraps, is a Retryable failure.
func IsRetryable(err error) bool {
	var r *retryableError
	return errors.As(err, &r)
}

// After returns the delay a Retryable failure asked for before the next attempt.
func After(err error) (time.Duration, bool) {
	var r *retryableError
	if errors.As(err, &r) && r.after > 0 {
		return r.after, true
	}
	return 0, false
}

// Policy decides how often and how long to wait before trying a Work item again. The zero value is the
// policy of a real run: 3 attempts, waits of 1s then 2s, and no wait longer than 1 minute.
type Policy struct {
	// Attempts is the most times the work is tried; zero means 3.
	Attempts int
	// Backoff is the wait before the second attempt, doubling after each; zero means 1 second.
	Backoff time.Duration
	// MaxWait is the longest wait accepted, Retry-After included; a failure asking for more is not retried.
	// Zero means 1 minute.
	MaxWait time.Duration
	// Wait pauses for d and returns early with the context's error when ctx ends; nil waits on a timer.
	// Tests replace it so no test sleeps.
	Wait func(ctx context.Context, d time.Duration) error
}

// Do calls fn until it succeeds, fails permanently or runs out of attempts. It returns how many retries
// were made (attempts minus one) and the last error. A cancelled ctx stops it before the next attempt and
// during a backoff wait, returning the context's error.
func (p Policy) Do(ctx context.Context, fn func() error) (retries int, err error) {
	attempts, backoff, maxWait := p.Attempts, p.Backoff, p.MaxWait
	if attempts <= 0 {
		attempts = 3
	}
	if backoff <= 0 {
		backoff = time.Second
	}
	if maxWait <= 0 {
		maxWait = time.Minute
	}
	wait := p.Wait
	if wait == nil {
		wait = timerWait
	}
	for attempt := 1; ; attempt++ {
		if cerr := ctx.Err(); cerr != nil {
			return retries, cerr
		}
		err = fn()
		if err == nil || !IsRetryable(err) || attempt >= attempts {
			return retries, err
		}
		d := backoff
		if after, ok := After(err); ok {
			d = after
		}
		if d > maxWait {
			return retries, err
		}
		if werr := wait(ctx, d); werr != nil {
			return retries, werr
		}
		retries++
		backoff *= 2
	}
}

// MaxAttempts is the most times a Work item is tried: Attempts, or 3 when it is zero.
func (p Policy) MaxAttempts() int {
	if p.Attempts <= 0 {
		return 3
	}
	return p.Attempts
}

// BackoffAfter is the wait before the next attempt once a Work item has failed `failures` times: Backoff
// (1 second when zero) for the first, doubling after each, and never more than MaxWait (1 minute when zero).
// An agent's claim uses it to hold a retried Work item back, where Do would sleep.
func (p Policy) BackoffAfter(failures int) time.Duration {
	d, limit := p.Backoff, p.MaxWait
	if d <= 0 {
		d = time.Second
	}
	if limit <= 0 {
		limit = time.Minute
	}
	for i := 1; i < failures && d < limit; i++ {
		d *= 2
	}
	return min(d, limit)
}

// timerWait sleeps for d, or until ctx ends.
func timerWait(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
