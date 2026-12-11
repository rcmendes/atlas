package cli_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

func commitSubjects(t *testing.T, repo string, subjects ...string) {
	t.Helper()
	for _, s := range subjects {
		git(t, repo, "commit", "-q", "--allow-empty", "-m", s)
	}
}

func TestSetupYesWritesTheDetectedRequirementPattern(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	commitSubjects(t, filepath.Join(root, "orders"), "acme-1a2b add x", "Acme-3c4d fix y", "ADR-0048 decide", "ADR-0049 more", "ADR-0050 more", "acme-5e6f z", "chore (#7)")
	defer cli.WithPullRequests(map[domain.RepositoryName][]ports.PullRequest{"acme/orders": {{Number: 7, Title: "acme-9z9z title"}}})()

	code, out, errOut := runCLI([]string{"setup", root, "--yes"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	yaml := read(t, filepath.Join(home, ".atlas", "acme", "acme", "workspace.yaml"))
	if !strings.Contains(yaml, "\nrequirements:\n    pattern: (?i)") || !strings.Contains(yaml, "acme") || !strings.Contains(yaml, "adr") {
		t.Errorf("pattern not written:\n%s", yaml)
	}
	if !strings.Contains(out, "Detected requirements.pattern") || !strings.Contains(out, "stay unmatched") {
		t.Errorf("proposal not shown with its match count and unmatched commits:\n%s", out)
	}
}

func TestSetupDeclinedProposalLeavesWorkspaceYamlWithoutPattern(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	commitSubjects(t, filepath.Join(root, "orders"), "acme-1a2b a", "acme-3c4d b", "acme-5e6f c")
	defer cli.WithPullRequests(nil)()

	code, out, errOut := runCLI([]string{"setup", root}, "y\nn\n")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if strings.Contains(read(t, filepath.Join(home, ".atlas", "acme", "acme", "workspace.yaml")), "\nrequirements:") {
		t.Error("pattern written without confirmation")
	}
}

func TestSetupWithoutIDsProposesNothing(t *testing.T) {
	setupHome(t)
	root := setupRoot(t)
	defer cli.WithPullRequests(nil)()

	_, out, _ := runCLI([]string{"setup", root, "--yes"}, "")
	if strings.Contains(out, "requirements.pattern") {
		t.Errorf("nothing to propose:\n%s", out)
	}
}
