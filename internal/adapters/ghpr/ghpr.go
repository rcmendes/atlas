// Package ghpr reads merged pull requests through the signed-in `gh` CLI (or GH_TOKEN in CI).
package ghpr

import (
	"encoding/json"
	"fmt"
	"os/exec"

	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

type Reader struct{}

var _ ports.PullRequestSource = Reader{}

// shortcut: first 1000 merged pull requests only; page when a Repository exceeds that.
func (Reader) MergedPullRequests(repo domain.RepositoryName, base string) ([]ports.PullRequest, error) {
	out, err := exec.Command("gh", "pr", "list", "-R", string(repo), "--state", "merged", "--base", base, "--limit", "1000",
		"--json", "number,title,body,mergeCommit,files").Output()
	if err != nil {
		return nil, fmt.Errorf("gh: %w", err)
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
