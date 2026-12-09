package ghpr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apoema/atlas/internal/domain"
)

func TestParseGhJSON(t *testing.T) {
	prs, err := parse([]byte(`[{"number":4,"title":"REQ-2 title","body":"Implements REQ-1","mergeCommit":{"oid":"abc"},"files":[{"path":"a/b.go"}]}]`))
	if err != nil || len(prs) != 1 || prs[0].Number != 4 || prs[0].Title != "REQ-2 title" || prs[0].MergeSHA != "abc" || prs[0].Files[0] != "a/b.go" {
		t.Fatal(err, prs)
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
	_, err := Reader{}.MergedPullRequests(domain.RepositoryName("acme/orders"), "main")
	if err == nil || !strings.Contains(err.Error(), "Could not resolve to a Repository") {
		t.Fatal(err)
	}
}
