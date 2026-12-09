package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apoema/atlas/internal/cli"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

// TestMain makes GitHub unavailable by default so no test calls it.
func TestMain(m *testing.M) {
	cli.WithPullRequests(nil)
	os.Exit(m.Run())
}

func prFixture(t *testing.T) (root, ws string) {
	root, ws, _ = fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders\"\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "REQ-9 from a commit")
	write(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\nrequirements:\n  pattern: 'REQ-[0-9]+'\n")
	return
}

func TestPullRequestDescriptionsArePrimaryRequirementSource(t *testing.T) {
	root, ws := prFixture(t)
	defer cli.WithPullRequests(map[domain.RepositoryName][]ports.PullRequest{
		"acme/orders": {{Number: 12, Body: "Closes REQ-3", MergeSHA: "m1", Files: []string{"src/x.rs"}}},
	})()
	if code, err := atlas(root, ws); code != 0 || !cleanRun(err) {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		RequirementHistory struct {
			Source  string
			Partial bool
		}
		Units []struct {
			Requirements []struct {
				ID, Source   string
				PullRequests []int
			}
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	r := m.Units[0].Requirements
	if m.RequirementHistory.Source != "pull_request" || m.RequirementHistory.Partial ||
		len(r) != 1 || r[0].ID != "REQ-3" || r[0].Source != "pull_request" || r[0].PullRequests[0] != 12 {
		t.Fatalf("%+v %s", m.RequirementHistory, raw)
	}
}

func TestWithoutGitHubAccessFallsBackToCommitsAndSaysSo(t *testing.T) {
	root, ws := prFixture(t)
	defer cli.WithPullRequests(nil)()
	code, err := atlas(root, ws)
	if code != 0 || !strings.Contains(err, "using commit messages") {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	if !strings.Contains(string(raw), `"source": "commit"`) || !strings.Contains(string(raw), `"partial": true`) || !strings.Contains(string(raw), "REQ-9") {
		t.Fatal(string(raw))
	}
}
