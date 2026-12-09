// Package ghpr reads merged pull requests through the signed-in `gh` CLI (or GH_TOKEN in CI).
package ghpr

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

type Reader struct{}

var _ ports.PullRequestSource = Reader{}

// run is a variable so tests can replace the gh CLI.
var run = func(args ...string) ([]byte, error) {
	cmd := exec.Command("gh", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("gh: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// shortcut: first 1000 merged pull requests only; page when a Repository exceeds that.
func (Reader) MergedPullRequests(repo domain.RepositoryName, base string) ([]ports.PullRequest, error) {
	out, err := run("pr", "list", "-R", string(repo), "--state", "merged", "--base", base, "--limit", "1000",
		"--json", "number,title,body,mergeCommit,files")
	if err != nil {
		return nil, err
	}
	return parse(out)
}

func parse(raw []byte) ([]ports.PullRequest, error) {
	var in []struct {
		Number      int
		Title       string
		Body        string
		MergeCommit struct{ OID string }
		Files       []struct{ Path string }
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	var prs []ports.PullRequest
	for _, p := range in {
		pr := ports.PullRequest{Number: p.Number, Title: p.Title, Body: p.Body, MergeSHA: p.MergeCommit.OID}
		for _, f := range p.Files {
			pr.Files = append(pr.Files, f.Path)
		}
		prs = append(prs, pr)
	}
	return prs, nil
}
