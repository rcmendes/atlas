// Package ghpr reads merged pull requests through the signed-in `gh` CLI (or GH_TOKEN in CI).
package ghpr

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/retry"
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
		return nil, fmt.Errorf("gh: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// shortcut: files(first:100) caps the changed paths of a single pull request, as `gh pr list --json files` did.
const prPageQuery = `query($owner:String!,$repo:String!,$base:String!,$cursor:String){` +
	`repository(owner:$owner,name:$repo){pullRequests(states:MERGED,baseRefName:$base,first:50,after:$cursor,` +
	`orderBy:{field:UPDATED_AT,direction:DESC}){` +
	`nodes{number updatedAt title body mergeCommit{oid} files(first:100){nodes{path} pageInfo{hasNextPage}}}` +
	`pageInfo{hasNextPage endCursor}}}}`

// watermarkOverlap is how far before the watermark a fetch reaches back: GitHub stamps updatedAt before the write
// is visible, so a pull request stamped just before the watermark may have appeared only after it was read.
// Pull requests fetched twice are merged by number.
const watermarkOverlap = 5 * time.Minute

// MergedPullRequests lists the pull requests merged into base that GitHub last updated at or after since, an
// RFC 3339 time ("" lists them all), less watermarkOverlap, newest-updated first. Its watermark is the since to pass next time: the
// update time of the newest-updated one, read from the first page so an edit made while paging is fetched next
// time; since itself when nothing was updated.
func (Reader) MergedPullRequests(repo domain.RepositoryName, base, since string) (prs []ports.PullRequest, watermark string, err error) {
	owner, name, ok := strings.Cut(string(repo), "/")
	if !ok || name == "" {
		return nil, "", fmt.Errorf("repository %q is not owner/name", repo)
	}
	var floor time.Time
	if since != "" {
		if floor, err = time.Parse(time.RFC3339, since); err != nil {
			return nil, "", fmt.Errorf("watermark %q: %v", since, err)
		}
		floor = floor.Add(-watermarkOverlap)
	}
	watermark = since
	cursor := ""
	for {
		args := []string{"api", "graphql", "-f", "query=" + prPageQuery,
			"-F", "owner=" + owner, "-F", "repo=" + name, "-F", "base=" + base}
		if cursor != "" {
			args = append(args, "-F", "cursor="+cursor)
		}
		out, err := run(args...)
		if err != nil {
			return nil, "", classify(err)
		}
		page, err := parsePage(out)
		if err != nil {
			return nil, "", err
		}
		for i, pr := range page.prs {
			if since != "" {
				updated, err := time.Parse(time.RFC3339, page.updated[i])
				if err != nil {
					return nil, "", fmt.Errorf("pull request #%d: updatedAt %q: %w", pr.Number, page.updated[i], err)
				}
				if updated.Before(floor) {
					return prs, watermark, nil
				}
			}
			if cursor == "" && i == 0 {
				watermark = page.updated[i]
			}
			prs = append(prs, pr)
		}
		if !page.hasNext {
			return prs, watermark, nil
		}
		cursor = page.endCursor
	}
}

var retryAfterRe = regexp.MustCompile(`(?i)retry-after:?\s*(\d+)`)

// classify marks a gh failure as a Retryable failure when it is a rate limit (primary or secondary), a
// 429 or a 5xx, and keeps the Retry-After seconds when the message carries them. gh prints response
// headers only when asked, so the delay is often absent and the policy's backoff applies instead.
func classify(err error) error {
	if marked := retry.TransientIO(err); marked != err {
		return marked
	}
	msg := strings.ToLower(err.Error())
	retryable := strings.Contains(msg, "rate limit") || strings.Contains(msg, "http 429")
	for _, code := range []string{"http 500", "http 502", "http 503", "http 504"} {
		retryable = retryable || strings.Contains(msg, code)
	}
	if !retryable {
		return err
	}
	if m := retryAfterRe.FindStringSubmatch(err.Error()); m != nil {
		if secs, perr := strconv.Atoi(m[1]); perr == nil && secs > 0 {
			return retry.RetryableAfter(err, time.Duration(secs)*time.Second)
		}
	}
	return retry.Retryable(err)
}

type prPage struct {
	prs []ports.PullRequest
	// updated holds each pull request's updatedAt, in the order of prs.
	updated   []string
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
						UpdatedAt   string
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
		Errors []struct{ Type, Message string }
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return prPage{}, err
	}
	if len(in.Errors) > 0 {
		err := fmt.Errorf("gh: %s", in.Errors[0].Message)
		if in.Errors[0].Type == "RATE_LIMITED" {
			return prPage{}, retry.Retryable(err)
		}
		return prPage{}, err
	}
	if in.Data.Repository == nil {
		return prPage{}, fmt.Errorf("gh: repository not found or not visible")
	}
	prs := in.Data.Repository.PullRequests
	var out []ports.PullRequest
	var updated []string
	for _, n := range prs.Nodes {
		updated = append(updated, n.UpdatedAt)
		pr := ports.PullRequest{Number: n.Number, Title: n.Title, Body: n.Body, FilesTruncated: n.Files.PageInfo.HasNextPage}
		if n.MergeCommit != nil {
			pr.MergeSHA = n.MergeCommit.OID
		}
		for _, f := range n.Files.Nodes {
			pr.Files = append(pr.Files, f.Path)
		}
		out = append(out, pr)
	}
	return prPage{prs: out, updated: updated, hasNext: prs.PageInfo.HasNextPage, endCursor: prs.PageInfo.EndCursor}, nil
}
