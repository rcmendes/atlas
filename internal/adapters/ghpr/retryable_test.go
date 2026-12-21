package ghpr

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/retry"
)

func TestMergedPullRequestsMarksRateLimitsAndServerErrorsRetryable(t *testing.T) {
	for _, tc := range []struct {
		name      string
		stderr    string
		retryable bool
		after     time.Duration
	}{
		{"primary rate limit", "gh: HTTP 403: API rate limit exceeded for user ID 1.", true, 0},
		{"secondary rate limit", "gh: You have exceeded a secondary rate limit. Please wait a few minutes", true, 0},
		{"too many requests", "gh: HTTP 429: Too Many Requests", true, 0},
		{"bad gateway", "gh: HTTP 502: Bad Gateway", true, 0},
		{"retry after seconds", "gh: HTTP 403: rate limit. Retry-After: 30", true, 30 * time.Second},
		{"not logged in", "gh: To get started with GitHub CLI, please run:  gh auth login", false, 0},
		{"not found", "gh: HTTP 404: Not Found", false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := run
			t.Cleanup(func() { run = old })
			run = func(...string) ([]byte, error) { return nil, errors.New(tc.stderr) }
			_, _, err := Reader{}.MergedPullRequests(domain.RepositoryName("acme/orders"), "main", "")
			if err == nil {
				t.Fatal("MergedPullRequests error = nil, want the gh failure")
			}
			if got := retry.IsRetryable(err); got != tc.retryable {
				t.Errorf("IsRetryable(%q) = %v, want %v", err, got, tc.retryable)
			}
			if after, _ := retry.After(err); after != tc.after {
				t.Errorf("After(%q) = %v, want %v", err, after, tc.after)
			}
		})
	}
}

func TestMergedPullRequestsMarksAGraphQLRateLimitErrorRetryable(t *testing.T) {
	old := run
	t.Cleanup(func() { run = old })
	run = func(...string) ([]byte, error) {
		return []byte(`{"errors":[{"type":"RATE_LIMITED","message":"API rate limit already exceeded"}]}`), nil
	}
	_, _, err := Reader{}.MergedPullRequests(domain.RepositoryName("acme/orders"), "main", "")
	if err == nil || !retry.IsRetryable(err) {
		t.Fatalf("MergedPullRequests error = %v, want a Retryable failure", err)
	}
}

type timeoutError struct{}

func (timeoutError) Error() string   { return "dial tcp: i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return false }

func TestMergedPullRequestsMarksTransientIOFailuresRetryableAndPermanentOnesNot(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		retryable bool
	}{
		{"network timeout", fmt.Errorf("gh: %w", timeoutError{}), true},
		{"connection reset", fmt.Errorf("gh: %w", &net.OpError{Op: "read", Err: syscall.ECONNRESET}), true},
		{"EIO", fmt.Errorf("gh: %w", &os.PathError{Op: "read", Path: "pipe", Err: syscall.EIO}), true},
		{"unexpected EOF", fmt.Errorf("gh: %w", io.ErrUnexpectedEOF), true},
		{"ENOENT", fmt.Errorf("gh: %w", &exec.Error{Name: "gh", Err: exec.ErrNotFound}), false},
		{"EACCES", fmt.Errorf("gh: %w", &os.PathError{Op: "fork/exec", Path: "gh", Err: syscall.EACCES}), false},
		{"plain failure", errors.New("gh: not logged in"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			old := run
			t.Cleanup(func() { run = old })
			run = func(...string) ([]byte, error) { return nil, tc.err }
			_, _, err := Reader{}.MergedPullRequests(domain.RepositoryName("acme/api"), "main", "")
			if got := retry.IsRetryable(err); got != tc.retryable {
				t.Errorf("IsRetryable(%v) = %v, want %v", err, got, tc.retryable)
			}
		})
	}
}
