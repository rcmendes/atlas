// Package ghpr reads merged pull requests through the signed-in `gh` CLI (or GH_TOKEN in CI).
package ghpr

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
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

// shortcut: files(first:100) caps the changed paths of a single pull request, as `gh pr list --json files` did.
const prPageQuery = `query($owner:String!,$repo:String!,$base:String!,$cursor:String){` +
	`repository(owner:$owner,name:$repo){pullRequests(states:MERGED,baseRefName:$base,first:50,after:$cursor){` +
	`nodes{number title body mergeCommit{oid} files(first:100){nodes{path} pageInfo{hasNextPage}}}` +
	`pageInfo{hasNextPage endCursor}}}}`

// MergedPullRequests lists every pull request merged into base, paging through the GraphQL API.
func (Reader) MergedPullRequests(repo domain.RepositoryName, base string) ([]ports.PullRequest, error) {
	owner, name, ok := strings.Cut(string(repo), "/")
	if !ok || name == "" {
		return nil, fmt.Errorf("repository %q is not owner/name", repo)
	}
	var prs []ports.PullRequest
	cursor := ""
	for {
		args := []string{"api", "graphql", "-f", "query=" + prPageQuery,
			"-F", "owner=" + owner, "-F", "repo=" + name, "-F", "base=" + base}
		if cursor != "" {
			args = append(args, "-F", "cursor="+cursor)
		}
		out, err := run(args...)
		if err != nil {
			return nil, err
		}
		page, err := parsePage(out)
		if err != nil {
			return nil, err
		}
		prs = append(prs, page.prs...)
		if !page.hasNext {
			return prs, nil
		}
		cursor = page.endCursor
	}
}

type prPage struct {
	prs       []ports.PullRequest
	hasNext   bool
	endCursor string
}

func parsePage(raw []byte) (prPage, error) {
	var in struct {
		Data struct {
			Repository *struct {
				PullRequests struct {
					Nodes []struct {
						Number      int
						Title       string
						Body        string
						MergeCommit *struct{ OID string }
						Files       struct {
							Nodes    []struct{ Path string }
							PageInfo struct{ HasNextPage bool }
						}
					}
					PageInfo struct {
						HasNextPage bool
						EndCursor   string
					}
				} `json:"pullRequests"`
			} `json:"repository"`
		} `json:"data"`
		Errors []struct{ Message string }
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return prPage{}, err
	}
	if len(in.Errors) > 0 {
		return prPage{}, fmt.Errorf("gh: %s", in.Errors[0].Message)
	}
	if in.Data.Repository == nil {
		return prPage{}, fmt.Errorf("gh: repository not found or not visible")
	}
	prs := in.Data.Repository.PullRequests
	var out []ports.PullRequest
	for _, n := range prs.Nodes {
		pr := ports.PullRequest{Number: n.Number, Title: n.Title, Body: n.Body, FilesTruncated: n.Files.PageInfo.HasNextPage}
		if n.MergeCommit != nil {
			pr.MergeSHA = n.MergeCommit.OID
		}
		for _, f := range n.Files.Nodes {
			pr.Files = append(pr.Files, f.Path)
		}
		out = append(out, pr)
	}
	return prPage{prs: out, hasNext: prs.PageInfo.HasNextPage, endCursor: prs.PageInfo.EndCursor}, nil
}
