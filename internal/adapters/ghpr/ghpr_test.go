package ghpr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/domain"
)

const page1 = `{"data":{"repository":{"pullRequests":{"nodes":[` +
	`{"number":4,"title":"REQ-2 title","body":"Implements REQ-1","mergeCommit":{"oid":"abc"},"files":{"nodes":[{"path":"a/b.go"}]}},` +
	`{"number":5,"title":"t","body":"","mergeCommit":null,"files":{"nodes":[]}}` +
	`],"pageInfo":{"hasNextPage":true,"endCursor":"cur1"}}}}}`

const page2 = `{"data":{"repository":{"pullRequests":{"nodes":[` +
	`{"number":6,"title":"u","body":"","mergeCommit":{"oid":"def"},"files":{"nodes":[{"path":"c.go"},{"path":"d.go"}]}}` +
	`],"pageInfo":{"hasNextPage":false,"endCursor":""}}}}}`

func TestParsePage(t *testing.T) {
	p, err := parsePage([]byte(page1))
	if err != nil || !p.hasNext || p.endCursor != "cur1" || len(p.prs) != 2 {
		t.Fatal(err, p)
	}
	pr := p.prs[0]
	if pr.Number != 4 || pr.Title != "REQ-2 title" || pr.MergeSHA != "abc" || pr.Files[0] != "a/b.go" {
		t.Fatal(pr)
	}
	if p.prs[1].MergeSHA != "" {
		t.Fatal(p.prs[1])
	}
}

func TestMergedPullRequestsPaginates(t *testing.T) {
	old := run
	defer func() { run = old }()
	var cursors []string
	run = func(args ...string) ([]byte, error) {
		cursor := ""
		for i, a := range args {
			if a == "-F" && i+1 < len(args) && strings.HasPrefix(args[i+1], "cursor=") {
				cursor = strings.TrimPrefix(args[i+1], "cursor=")
			}
		}
		cursors = append(cursors, cursor)
		if cursor == "" {
			return []byte(page1), nil
		}
		return []byte(page2), nil
	}
	prs, _, err := Reader{}.MergedPullRequests(domain.RepositoryName("acme/orders"), "main", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(prs) != 3 || prs[2].Number != 6 || prs[2].MergeSHA != "def" || len(prs[2].Files) != 2 {
		t.Fatalf("%+v", prs)
	}
	if len(cursors) != 2 || cursors[0] != "" || cursors[1] != "cur1" {
		t.Fatalf("%v", cursors)
	}
}

// A fetch since a watermark asks for the newest-updated first, stops at the first pull request updated more than
// the overlap before it without asking for another page, and returns the newest update time as the next watermark.
func TestMergedPullRequestsSinceStopsAtTheWatermark(t *testing.T) {
	old := run
	defer func() { run = old }()
	pages := []string{
		`{"data":{"repository":{"pullRequests":{"nodes":[` +
			`{"number":9,"updatedAt":"2026-12-18T10:00:00Z","title":"new","files":{"nodes":[]}},` +
			`{"number":3,"updatedAt":"2026-12-17T08:55:00Z","title":"within the overlap","files":{"nodes":[]}}` +
			`],"pageInfo":{"hasNextPage":true,"endCursor":"cur1"}}}}}`,
		`{"data":{"repository":{"pullRequests":{"nodes":[` +
			`{"number":7,"updatedAt":"2026-12-17T08:54:59Z","title":"older","files":{"nodes":[]}},` +
			`{"number":2,"updatedAt":"2026-12-01T00:00:00Z","title":"older still","files":{"nodes":[]}}` +
			`],"pageInfo":{"hasNextPage":true,"endCursor":"cur2"}}}}}`,
	}
	var calls int
	run = func(args ...string) ([]byte, error) {
		if !strings.Contains(strings.Join(args, " "), "orderBy:{field:UPDATED_AT,direction:DESC}") {
			t.Fatalf("query does not ask for the newest-updated first: %v", args)
		}
		calls++
		if calls > len(pages) {
			t.Fatal("asked for a page past the watermark")
		}
		return []byte(pages[calls-1]), nil
	}
	prs, mark, err := Reader{}.MergedPullRequests(domain.RepositoryName("acme/orders"), "main", "2026-12-17T09:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	if len(prs) != 2 || prs[0].Number != 9 || prs[1].Number != 3 || calls != 2 {
		t.Fatalf("got %+v after %d calls, want #9 and #3 after 2", prs, calls)
	}
	if mark != "2026-12-18T10:00:00Z" {
		t.Fatalf("watermark = %q, want the newest update time", mark)
	}
	// Nothing updated since: the watermark stays.
	pages, calls = []string{`{"data":{"repository":{"pullRequests":{"nodes":[{"number":9,"updatedAt":"2026-12-18T10:00:00Z","files":{"nodes":[]}}],"pageInfo":{"hasNextPage":true,"endCursor":"c"}}}}}`}, 0
	prs, mark, err = Reader{}.MergedPullRequests(domain.RepositoryName("acme/orders"), "main", "2026-12-19T00:00:00Z")
	if err != nil || len(prs) != 0 || mark != "2026-12-19T00:00:00Z" {
		t.Fatalf("got %+v, %q, %v; want none and the same watermark", prs, mark, err)
	}
}

// A failing gh must surface its stderr, otherwise scans cannot say why PR history was unavailable.
func TestMergedPullRequestsSurfacesGhStderr(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\necho 'GraphQL: Could not resolve to a Repository' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, _, err := Reader{}.MergedPullRequests(domain.RepositoryName("acme/orders"), "main", "")
	if err == nil || !strings.Contains(err.Error(), "Could not resolve to a Repository") {
		t.Fatal(err)
	}
}

func TestPageMarksPullRequestsWithTruncatedFileLists(t *testing.T) {
	p, err := parsePage([]byte(`{"data":{"repository":{"pullRequests":{"nodes":[{"number":1,"title":"t","body":"","mergeCommit":null,"files":{"nodes":[],"pageInfo":{"hasNextPage":true}}}],"pageInfo":{"hasNextPage":false,"endCursor":""}}}}}`))
	if err != nil || !p.prs[0].FilesTruncated {
		t.Fatal(err, p)
	}
}
