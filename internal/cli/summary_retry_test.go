package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/retry"
)

// noSleep makes every retry wait instant for the test, so none sleeps, and restores the policy afterwards.
// It returns a function giving the waits asked for so far; workers may retry in parallel, so it is safe for
// concurrent use.
func noSleep(t *testing.T) func() []time.Duration {
	t.Helper()
	var mu sync.Mutex
	var delays []time.Duration
	old := retryPolicy
	retryPolicy = retry.Policy{Wait: func(ctx context.Context, d time.Duration) error {
		mu.Lock()
		defer mu.Unlock()
		delays = append(delays, d)
		return ctx.Err()
	}}
	t.Cleanup(func() { retryPolicy = old })
	return func() []time.Duration {
		mu.Lock()
		defer mu.Unlock()
		return append([]time.Duration(nil), delays...)
	}
}

// busyExtractor is an Extractor whose Repository is busy for its first failures calls.
type busyExtractor struct {
	failures int
	calls    *int
}

func (busyExtractor) Name() string       { return "busy" }
func (busyExtractor) Stage() ports.Stage { return 0 }
func (b busyExtractor) Extract(ports.RepositoryView, []domain.UnitFact) ([]domain.UnitFact, error) {
	*b.calls++
	if *b.calls <= b.failures {
		return nil, retry.Retryable(errors.New("git index is locked"))
	}
	return nil, nil
}

func withBusyExtractor(t *testing.T, failures int) *int {
	t.Helper()
	calls := new(int)
	old := extractors
	extractors = func() []ports.Extractor { return append(old(), busyExtractor{failures: failures, calls: calls}) }
	t.Cleanup(func() { extractors = old })
	return calls
}

func TestScanSummaryShowsTheRetriesOfARepositoryThatRecovered(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withTerminalStderr(t)
	noSleep(t)
	calls := withBusyExtractor(t, 2)
	root, ws := summaryFixture(t)
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatalf("exit %d, want 0 after 2 retries:\n%s", code, stderr.String())
	}
	if *calls != 3 {
		t.Errorf("extractor called %d times, want 3", *calls)
	}
	if want := "Retries: 2 (acme/orders 2)."; !strings.Contains(stderr.String(), want) {
		t.Errorf("summary lacks %q:\n%s", want, stderr.String())
	}
}

func TestScanSummaryOmitsTheRetriesLineWhenNothingWasRetried(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withTerminalStderr(t)
	noSleep(t)
	root, ws := summaryFixture(t)
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatalf("exit %d:\n%s", code, stderr.String())
	}
	if strings.Contains(stderr.String(), "Retries:") {
		t.Errorf("summary has a Retries line although nothing was retried:\n%s", stderr.String())
	}
}

func TestScanWithARepositoryFailingThreeTimesLeavesTheMapAndNamesTheAttempts(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withTerminalStderr(t)
	noSleep(t)
	calls := withBusyExtractor(t, 99)
	root, ws := summaryFixture(t)
	var stderr bytes.Buffer
	code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr)
	if code == 0 {
		t.Fatalf("exit 0, want non-zero when a Repository failed after its retries:\n%s", stderr.String())
	}
	if *calls != 3 {
		t.Errorf("extractor called %d times, want exactly 3", *calls)
	}
	for _, want := range []string{"acme/orders: failed after 3 attempts", "Map left unchanged", "Retries: 2 (acme/orders 2)."} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, stderr.String())
		}
	}
	if _, err := os.Stat(filepath.Join(ws, "map.json")); err == nil {
		t.Error("map.json was written although a Repository failed")
	}
}

func TestScanRetriesARateLimitedPullRequestCallBeforeFallingBackToCommitMessages(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withTerminalStderr(t)
	waits := noSleep(t)
	calls := 0
	old := pullRequests
	pullRequests = func(domain.RepositoryName, string) ([]ports.PullRequest, error) {
		calls++
		return nil, retry.RetryableAfter(errors.New("gh: API rate limit exceeded"), 3*time.Second)
	}
	t.Cleanup(func() { pullRequests = old })
	root, ws := summaryFixture(t)
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\nrequirements:\n  pattern: 'REQ-[0-9]+'\n")
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatalf("exit %d, want the fallback to succeed:\n%s", code, stderr.String())
	}
	if delays := waits(); calls != 3 || len(delays) != 2 || delays[0] != 3*time.Second {
		t.Errorf("PullRequests called %d times with waits %v, want 3 calls and the 3s Retry-After honoured", calls, delays)
	}
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatalf("os.ReadFile(map.json): %v", err)
	}
	if !strings.Contains(string(raw), `"partial": true`) && !strings.Contains(string(raw), `"partial":true`) {
		t.Errorf("map.json does not mark the Requirement history partial:\n%s", raw)
	}
}
