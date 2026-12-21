package cli

import (
	"errors"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// WithPullRequests replaces GitHub access; a nil map entry means access is unavailable for that Repository.
// Every call lists them all, with no watermark, so the next scan lists them all again.
func WithPullRequests(by map[domain.RepositoryName][]ports.PullRequest) func() {
	return WithPullRequestSource(func(n domain.RepositoryName, _, _ string) ([]ports.PullRequest, string, error) {
		prs, ok := by[n]
		if !ok {
			return nil, "", errors.New("no access")
		}
		return prs, "", nil
	})
}

// WithPullRequestSource replaces GitHub access with source.
func WithPullRequestSource(source func(n domain.RepositoryName, base, since string) ([]ports.PullRequest, string, error)) func() {
	old := pullRequests
	pullRequests = source
	return func() { pullRequests = old }
}
