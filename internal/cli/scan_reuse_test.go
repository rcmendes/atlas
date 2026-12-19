package cli_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/buildinfo"
	"github.com/rcmendes/atlas/internal/cli"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// releaseBuild makes the test's scans run as a release build, which keeps and reuses the scan cache.
func releaseBuild(tb testing.TB) {
	tb.Helper()
	old := buildinfo.Version
	buildinfo.Version = "v9.9.9"
	tb.Cleanup(func() { buildinfo.Version = old })
}

// scanMap runs atlas scan and returns the map.json it wrote and its log.
func scanMap(tb testing.TB, root, ws string, args ...string) (mapJSON []byte, log string) {
	tb.Helper()
	var errb bytes.Buffer
	if code := cli.Run(append([]string{"-C", ws, "scan", "--root", root}, args...), &errb); code != 0 {
		tb.Fatalf("scan %v exit %d:\n%s", args, code, errb.String())
	}
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		tb.Fatal(err)
	}
	return raw, errb.String()
}

// sameAsFresh checks got is byte for byte the map.json a --fresh scan of the same state writes.
func sameAsFresh(tb testing.TB, root, ws string, got []byte) {
	tb.Helper()
	fresh, log := scanMap(tb, root, ws, "--fresh")
	if !strings.Contains(log, "reused=0") {
		tb.Fatalf("--fresh reused a Repository:\n%s", log)
	}
	if !bytes.Equal(got, fresh) {
		tb.Fatalf("map.json after reuse differs from a --fresh scan:\n%s\n--- fresh ---\n%s", got, fresh)
	}
}

// ordersAndBilling adds a clone of acme/billing next to fixture's acme/orders and lists both in workspace.yaml.
func ordersAndBilling(t *testing.T) (root, ws string) {
	root, ws, _ = fixture(t)
	repo := filepath.Join(root, "billing")
	git(t, root, "init", "-q", "-b", "main", repo)
	addOrigin(t, repo)
	write(t, filepath.Join(repo, "go.mod"), "module github.com/acme/billing\n\ngo 1.22\n")
	write(t, filepath.Join(repo, "main.go"), "package main\n\nfunc main() {}\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git", "git@github.com:acme/billing.git"))
	return root, ws
}

func TestUnchangedRescanReusesEveryRepositoryAndWritesTheFreshMap(t *testing.T) {
	releaseBuild(t)
	root, ws := ordersAndBilling(t)
	scanMap(t, root, ws)
	got, log := scanMap(t, root, ws)
	if !strings.Contains(log, "reused=2 scanned=0") {
		t.Fatalf("unchanged rescan did not reuse both Repositories:\n%s", log)
	}
	sameAsFresh(t, root, ws, got)
}

func TestRescanAfterACommitScansOnlyThatRepository(t *testing.T) {
	releaseBuild(t)
	root, ws := ordersAndBilling(t)
	scanMap(t, root, ws)
	repo := filepath.Join(root, "billing")
	write(t, filepath.Join(repo, "cmd/tool/main.go"), "package main\n\nfunc main() {}\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "add a tool")
	got, log := scanMap(t, root, ws)
	if !strings.Contains(log, "reused=1 scanned=1") || !strings.Contains(log, "acme/orders reused") {
		t.Fatalf("rescan after a commit in acme/billing did not reuse acme/orders only:\n%s", log)
	}
	sameAsFresh(t, root, ws, got)
}

func TestReusedRepositoryReadsItsPullRequestsAgain(t *testing.T) {
	releaseBuild(t)
	root, ws := prFixture(t)
	prs := map[domain.RepositoryName][]ports.PullRequest{
		"acme/orders": {{Number: 12, Title: "REQ-5 in the title", MergeSHA: "m1", Files: []string{"src/x.rs"}}},
	}
	defer cli.WithPullRequests(prs)()
	scanMap(t, root, ws)
	// A pull request merged on GitHub that the clone has not fetched: the scanned SHA stays the same.
	prs["acme/orders"] = append(prs["acme/orders"], ports.PullRequest{Number: 13, Title: "REQ-7 merged upstream", MergeSHA: "m2", Files: []string{"Cargo.toml"}})
	got, log := scanMap(t, root, ws)
	if !strings.Contains(log, "reused=1 scanned=0") || !strings.Contains(string(got), "REQ-7") {
		t.Fatalf("reused Repository did not read its pull requests again:\n%s\n%s", log, got)
	}
	sameAsFresh(t, root, ws, got)
}

func TestRequirementHistoryFromCommitsOnlyIsReused(t *testing.T) {
	releaseBuild(t)
	root, ws := prFixture(t)
	defer cli.WithPullRequests(nil)() // gh unavailable: history falls back to commit messages
	scanMap(t, root, ws)
	got, log := scanMap(t, root, ws)
	if !strings.Contains(log, "reused=1 scanned=0") {
		t.Fatalf("a Repository whose history fell back to commits was not reused:\n%s", log)
	}
	sameAsFresh(t, root, ws, got)
}

// pullRequestHost is a fake GitHub that lists the pull requests updated at or after since, with the newest update
// time as the watermark, and records each call.
type pullRequestHost struct {
	prs      map[int]ports.PullRequest
	updated  map[int]string
	fail     bool
	sinces   []string
	returned []int
}

func (h *pullRequestHost) list(_ domain.RepositoryName, _, since string) ([]ports.PullRequest, string, error) {
	h.sinces = append(h.sinces, since)
	if h.fail {
		return nil, "", errors.New("no access")
	}
	mark, out := since, []ports.PullRequest{}
	h.returned = nil
	for n, pr := range h.prs {
		mark = max(mark, h.updated[n])
		if h.updated[n] >= since {
			out = append(out, pr)
			h.returned = append(h.returned, n)
		}
	}
	slices.Sort(h.returned)
	return out, mark, nil
}

func (h *pullRequestHost) put(pr ports.PullRequest, updated string) {
	h.prs[pr.Number], h.updated[pr.Number] = pr, updated
}

func newPullRequestHost() *pullRequestHost {
	h := &pullRequestHost{prs: map[int]ports.PullRequest{}, updated: map[int]string{}}
	h.put(ports.PullRequest{Number: 11, Title: "REQ-3 untouched", MergeSHA: "m0", Files: []string{"Cargo.toml"}}, "2026-12-01T00:00:00Z")
	h.put(ports.PullRequest{Number: 12, Title: "REQ-5 in the title", MergeSHA: "m1", Files: []string{"src/x.rs"}}, "2026-12-02T00:00:00Z")
	return h
}

func TestRescanFetchesOnlyPullRequestsUpdatedSinceTheLastScan(t *testing.T) {
	releaseBuild(t)
	root, ws := prFixture(t)
	host := newPullRequestHost()
	defer cli.WithPullRequestSource(host.list)()
	scanMap(t, root, ws)
	// On GitHub since: #13 merged and #12's title edited; #11 is unchanged.
	host.put(ports.PullRequest{Number: 13, Title: "REQ-7 merged upstream", MergeSHA: "m2", Files: []string{"Cargo.toml"}}, "2026-12-03T00:00:00Z")
	host.put(ports.PullRequest{Number: 12, Title: "REQ-6 retitled", MergeSHA: "m1", Files: []string{"src/x.rs"}}, "2026-12-03T00:00:01Z")
	got, _ := scanMap(t, root, ws)
	if host.sinces[1] != "2026-12-02T00:00:00Z" || !slices.Equal(host.returned, []int{12, 13}) {
		t.Fatalf("second scan fetched %v since %q, want #12 and #13 since the first scan's watermark", host.returned, host.sinces[1])
	}
	for _, id := range []string{"REQ-3", "REQ-6", "REQ-7"} {
		if !strings.Contains(string(got), id) {
			t.Fatalf("map.json lacks %s:\n%s", id, got)
		}
	}
	if strings.Contains(string(got), "REQ-5") {
		t.Fatalf("map.json keeps #12's old title:\n%s", got)
	}
	sameAsFresh(t, root, ws, got)
	if host.sinces[2] != "" {
		t.Fatalf("--fresh fetched since %q, want every pull request", host.sinces[2])
	}
}

func TestAFailedPullRequestFetchKeepsTheStoredPullRequests(t *testing.T) {
	releaseBuild(t)
	root, ws := prFixture(t)
	host := newPullRequestHost()
	defer cli.WithPullRequestSource(host.list)()
	scanMap(t, root, ws)
	host.fail = true
	if _, log := scanMap(t, root, ws); !strings.Contains(log, "pull request history unavailable") {
		t.Fatalf("a failed fetch did not fall back to commit messages:\n%s", log)
	}
	host.fail = false
	got, _ := scanMap(t, root, ws)
	if last := host.sinces[len(host.sinces)-1]; last != "2026-12-02T00:00:00Z" {
		t.Fatalf("scan after a failed fetch fetched since %q, want the watermark stored before it", last)
	}
	sameAsFresh(t, root, ws, got)
}
