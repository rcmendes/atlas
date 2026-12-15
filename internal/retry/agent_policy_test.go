package retry_test

import (
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/retry"
)

func TestPolicyDefaultsToThreeAttemptsWithOneSecondDoublingBackoffCappedAtAMinute(t *testing.T) {
	var p retry.Policy
	if got := p.MaxAttempts(); got != 3 {
		t.Errorf("MaxAttempts() = %d, want 3", got)
	}
	for failures, want := range map[int]time.Duration{1: time.Second, 2: 2 * time.Second, 3: 4 * time.Second, 10: time.Minute} {
		if got := p.BackoffAfter(failures); got != want {
			t.Errorf("BackoffAfter(%d) = %s, want %s", failures, got, want)
		}
	}
	if got := (retry.Policy{Attempts: 5}).MaxAttempts(); got != 5 {
		t.Errorf("MaxAttempts() with Attempts 5 = %d, want 5", got)
	}
}
