package cli

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanSummaryCountsEntryPointsAndNamesRepositoriesWithoutLinks(t *testing.T) {
	withTerminalStderr(t)
	root, ws := summaryFixture(t)
	repo := filepath.Join(root, "orders")
	summaryWrite(t, filepath.Join(repo, "openapi.yaml"), "openapi: 3.0.0\ninfo:\n  title: Orders API\npaths:\n  /orders:\n    get: {}\n    post: {}\n")
	summaryGit(t, repo, "add", ".")
	summaryGit(t, repo, "commit", "-q", "-m", "api")
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	out := stderr.String()
	if !strings.Contains(out, "Entry points: 2 HTTP") || !strings.Contains(out, "no links (unknown host or no remote)") {
		t.Errorf("summary lacks the count or the no-link note:\n%s", out)
	}
}
