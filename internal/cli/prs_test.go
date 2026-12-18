package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

var realHome string

// TestMain makes GitHub unavailable by default so no test calls it, and points
// HOME at a throwaway directory so no test can rewrite the real ~/.claude or ~/.atlas.
func TestMain(m *testing.M) {
	cli.WithPullRequests(nil)
	realHome, _ = os.UserHomeDir()
	sandbox, err := os.MkdirTemp("", "atlas-test-home")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", sandbox)
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(sandbox, ".config"))
	code := m.Run()
	os.RemoveAll(sandbox)
	os.Exit(code)
}

func TestSuiteNeverResolvesTheRealHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if home == realHome || !strings.HasPrefix(home, os.TempDir()) {
		t.Fatalf("tests resolve HOME=%q (real home %q); isolate it in TestMain", home, realHome)
	}
}

func prFixture(t *testing.T) (root, ws string) {
	root, ws, _ = fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders\"\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "REQ-9 from a commit")
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\nrequirements:\n  pattern: 'REQ-[0-9]+'\n")
	return
}

func TestPullRequestsAndCommitsBothFeedRequirementHistory(t *testing.T) {
	root, ws := prFixture(t)
	defer cli.WithPullRequests(map[domain.RepositoryName][]ports.PullRequest{
		"acme/orders": {{Number: 12, Title: "REQ-5 in the title", Body: "Closes REQ-3", MergeSHA: "m1", Files: []string{"src/x.rs"}}},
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
				Commits      []string
				PullRequests []int
			}
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m.RequirementHistory.Source != "mixed" || m.RequirementHistory.Partial {
		t.Fatalf("%+v %s", m.RequirementHistory, raw)
	}
	got := map[string]struct {
		source  string
		commits int
		prs     []int
	}{}
	for _, r := range m.Units[0].Requirements {
		got[r.ID] = struct {
			source  string
			commits int
			prs     []int
		}{r.Source, len(r.Commits), r.PullRequests}
	}
	// REQ-9 comes only from the direct-to-default commit; REQ-3 and REQ-5 only from the pull request (body and title).
	if g := got["REQ-9"]; g.source != "commit" || g.commits != 1 || len(g.prs) != 0 {
		t.Fatalf("REQ-9: %+v", g)
	}
	for _, id := range []string{"REQ-3", "REQ-5"} {
		if g := got[id]; g.source != "pull_request" || g.commits != 1 || len(g.prs) != 1 || g.prs[0] != 12 {
			t.Fatalf("%s: %+v", id, g)
		}
	}
}

// With pull request access working but nothing cited, the history source is pull_request, not mixed.
func TestRequirementHistorySourceWithNoCitations(t *testing.T) {
	root, ws, _ := fixture(t)
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\nrequirements:\n  pattern: 'REQ-[0-9]+'\n")
	defer cli.WithPullRequests(map[domain.RepositoryName][]ports.PullRequest{"acme/orders": {}})()
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	if !strings.Contains(string(raw), `"source": "pull_request"`) || strings.Contains(string(raw), `"source": "mixed"`) {
		t.Fatal(string(raw))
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

func TestTruncatedPullRequestFilesMarkHistoryPartial(t *testing.T) {
	root, ws := prFixture(t)
	defer cli.WithPullRequests(map[domain.RepositoryName][]ports.PullRequest{
		"acme/orders": {{Number: 12, Title: "REQ-5", MergeSHA: "m1", Files: []string{"src/x.rs"}, FilesTruncated: true}},
	})()
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	if !strings.Contains(string(raw), `"partial": true`) {
		t.Fatal(string(raw))
	}
}

func TestRequirementHintIsTheCitingPullRequestTitle(t *testing.T) {
	root, ws := prFixture(t)
	defer cli.WithPullRequests(map[domain.RepositoryName][]ports.PullRequest{
		"acme/orders": {{Number: 12, Title: "REQ-5 Add `export`", MergeSHA: "m1", Files: []string{"src/x.rs"}}},
	})()
	if code, err := atlas(root, ws); code != 0 || !cleanRun(err) {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct{ Requirements []struct{ ID, Hint string } }
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	hints := map[string]string{}
	for _, r := range m.Units[0].Requirements {
		hints[r.ID] = r.Hint
	}
	if hints["REQ-5"] != "REQ-5 Add `export`" || hints["REQ-9"] != "" {
		t.Fatalf("hints %v\n%s", hints, raw)
	}
	md, _ := os.ReadFile(filepath.Join(ws, "units", "acme__orders.md"))
	if !strings.Contains(string(md), "REQ-5 (pull_request #12 m1) — `` REQ-5 Add `export` ``") {
		t.Fatalf("markdown lacks hint:\n%s", md)
	}
}
