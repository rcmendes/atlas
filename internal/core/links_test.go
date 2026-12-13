package core_test

import (
	"testing"

	"github.com/rcmendes/atlas/internal/core"
)

func TestWebBaseEscapesPathSegments(t *testing.T) {
	for remote, want := range map[string]string{
		"https://github.com/acme/orders.git":        "https://github.com/acme/orders",
		"git@github.com:acme/my repo.git":           "https://github.com/acme/my%20repo",
		"https://gitlab.com/acme group/re%23po.git": "https://gitlab.com/acme%20group/re%23po",
		"ssh://git@bitbucket.org/acme/a%3Fb.git":    "https://bitbucket.org/acme/a%3Fb",
		"https://example.com/acme/orders.git":       "",
	} {
		if got := core.WebBase(remote); got != want {
			t.Errorf("%q: got %q want %q", remote, got, want)
		}
	}
}
