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

func TestReposWithAProfilePrintsOnlyItsCoreRepositories(t *testing.T) {
	ws := t.TempDir()
	write(t, filepath.Join(ws, "workspace.yaml"), twoProfiles)
	code, out, errOut := runCLI([]string{"-C", ws, "repos", "--profile", "everything"}, "")
	if code != 0 {
		t.Fatalf("atlas repos --profile everything = %d, %s", code, errOut)
	}
	want := []string{"git@github.com:acme/billing.git", "https://gitlab.com/acme/platform/tools"}
	if got := reposOutput(t, out); !slices.Equal(got, want) {
		t.Fatalf("atlas repos --profile everything printed %q, want %q", got, want)
	}
}

func TestReposWithAnUnknownProfileListsTheKnownOnes(t *testing.T) {
	ws := t.TempDir()
	write(t, filepath.Join(ws, "workspace.yaml"), twoProfiles)
	code, out, errOut := runCLI([]string{"-C", ws, "repos", "--profile", "nope"}, "")
	if code == 0 || out != "" || !strings.Contains(errOut, `"nope"`) || !strings.Contains(errOut, "payments, everything") {
		t.Fatalf("atlas repos --profile nope = %d, stdout %q, stderr %q; want a non-zero exit naming the known profiles", code, out, errOut)
	}
}

func TestACoreRepositoryFlaggedInAProfileIsAKnowledgeRepository(t *testing.T) {
	root, ws, _ := fixture(t)
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: docs\n    core:\n      - url: git@github.com:acme/orders.git\n        knowledge: true\n")
	if code, errOut := atlas(root, ws); code != 0 || !cleanRun(errOut) {
		t.Fatalf("atlas scan = %d, %s", code, errOut)
	}
	if m, _ := readMap(t, ws); len(m.Repositories) != 1 || m.Repositories[0].Name != "acme/orders" || !m.Repositories[0].Knowledge {
		t.Fatalf("map.json Repositories = %+v, want acme/orders as a Knowledge repository", m.Repositories)
	}
}

func TestOneRepositoryNameOnTwoHostsIsRefused(t *testing.T) {
	ws := t.TempDir()
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n"+
		"  - name: a\n    core:\n      - url: git@github.com:acme/orders.git\n"+
		"  - name: b\n    core:\n      - url: https://gitlab.com/acme/orders\n      - url: https://github.com/acme/orders\n")
	code, _, errOut := runCLI([]string{"-C", ws, "repos"}, "")
	if code == 0 || !strings.Contains(errOut, "profiles[1].core[0]") || !strings.Contains(errOut, "same folder") {
		t.Fatalf("atlas repos = %d, %s; want gitlab.com/acme/orders refused beside github.com/acme/orders", code, errOut)
	}
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n"+
		"  - name: a\n    core:\n      - url: git@github.com:acme/orders.git\n"+
		"  - name: b\n    core:\n      - url: https://github.com/acme/orders\n      - url: https://github.com/acme/orders\n")
	code, out, errOut := runCLI([]string{"-C", ws, "repos", "--profile", "b"}, "")
	if want := []string{"https://github.com/acme/orders"}; code != 0 || !slices.Equal(reposOutput(t, out), want) {
		t.Fatalf("atlas repos --profile b = %d, %q, %s; want %q", code, out, errOut, want)
	}
}

func TestProfilesWithNoCoreRepositoriesAreRefused(t *testing.T) {
	ws := t.TempDir()
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: empty\n")
	if code, _, errOut := runCLI([]string{"-C", ws, "repos"}, ""); code == 0 || !strings.Contains(errOut, "at least one") {
		t.Fatalf("atlas repos = %d, %s; want a refusal", code, errOut)
	}
}
