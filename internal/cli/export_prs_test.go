package cli

import (
	"errors"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// WithPullRequests replaces GitHub access; a nil map entry means access is unavailable for that Repository.
func WithPullRequests(by map[domain.RepositoryName][]ports.PullRequest) func() {
	old := pullRequests
	pullRequests = func(n domain.RepositoryName, _ string) ([]ports.PullRequest, error) {
		prs, ok := by[n]
		if !ok {
			return nil, errors.New("no access")
		}
		return prs, nil
	}
	return func() { pullRequests = old }
}
