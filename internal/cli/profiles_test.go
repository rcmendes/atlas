package cli_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const twoProfiles = "profiles:\n" +
	"  - name: payments\n" +
	"    core:\n" +
	"      - url: git@github.com:acme/orders.git\n" +
	"      - url: git@github.com:acme/billing.git\n" +
	"    owners: [github.com/acme]\n" +
	"    prefixes: [com.acme]\n" +
	"  - name: everything\n" +
	"    core:\n" +
	"      - url: git@github.com:acme/billing.git\n" +
	"      - url: https://gitlab.com/acme/platform/tools\n" +
	"    owners: [gitlab.com/acme/platform]\n"

func reposOutput(t *testing.T, out string) []string {
	t.Helper()
	return strings.Split(strings.TrimSpace(out), "\n")
}

func TestReposListsTheUnionOfEveryProfileCoreRepositoriesOnce(t *testing.T) {
	ws := t.TempDir()
	write(t, filepath.Join(ws, "workspace.yaml"), twoProfiles)
	code, out, errOut := runCLI([]string{"-C", ws, "repos"}, "")
	if code != 0 {
		t.Fatalf("atlas repos = %d, %s", code, errOut)
	}
	want := []string{"git@github.com:acme/orders.git", "git@github.com:acme/billing.git", "https://gitlab.com/acme/platform/tools"}
	if got := reposOutput(t, out); !slices.Equal(got, want) {
		t.Fatalf("atlas repos printed %q, want %q", got, want)
	}
}
