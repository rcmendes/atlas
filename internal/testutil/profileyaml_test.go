package testutil_test

import (
	"testing"

	"github.com/rcmendes/atlas/internal/testutil"
)

func TestProfileYAMLRendersTheDefaultWorkspaceProfile(t *testing.T) {
	for _, tc := range []struct{ got, want string }{
		{testutil.ProfileYAML(), "profiles:\n  - name: default\n    core: []\n"},
		{testutil.ProfileYAML("git@github.com:acme/orders.git", "https://github.com/acme/web.git"),
			"profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n      - url: https://github.com/acme/web.git\n"},
	} {
		if tc.got != tc.want {
			t.Errorf("got  %q\nwant %q", tc.got, tc.want)
		}
	}
}
