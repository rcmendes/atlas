package ghpr

import (
	"errors"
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
			_, err := Reader{}.MergedPullRequests(domain.RepositoryName("acme/orders"), "main")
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
	_, err := Reader{}.MergedPullRequests(domain.RepositoryName("acme/orders"), "main")
	if err == nil || !retry.IsRetryable(err) {
		t.Fatalf("MergedPullRequests error = %v, want a Retryable failure", err)
	}
}
