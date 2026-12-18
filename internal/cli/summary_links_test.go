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
	// An unknown host gives no links.
	summaryGit(t, repo, "remote", "set-url", "origin", "https://git.example.com/acme/orders.git")
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), profileYAML("https://git.example.com/acme/orders.git"))
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	out := stderr.String()
	if !strings.Contains(out, "Entry points: 2 HTTP") || !strings.Contains(out, "no links (unknown host or no remote)") {
		t.Errorf("summary lacks the count or the no-link note:\n%s", out)
	}
}

func TestScanSummaryCountsCommandEntryPoints(t *testing.T) {
	withTerminalStderr(t)
	root, ws := summaryFixture(t)
	repo := filepath.Join(root, "orders")
	summaryWrite(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	summaryWrite(t, filepath.Join(repo, ".atlas.yaml"), "units:\n  - path: \"\"\n    entry_points:\n      - {name: orders sync, path: cmd/sync.go}\n")
	summaryGit(t, repo, "add", ".")
	summaryGit(t, repo, "commit", "-q", "-m", "cmd")
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	if out := stderr.String(); !strings.Contains(out, "1 command") {
		t.Errorf("summary lacks the command count:\n%s", out)
	}
}
