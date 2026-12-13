package core

import (
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
)

// touches reports whether any file lies at or under dir ("" means the whole Repository).
func touches(files []string, dir string) bool {
	for _, f := range files {
		if dir == "" || f == dir || strings.HasPrefix(f, dir+"/") {
			return true
		}
	}
	return false
}

// AttachRequirements reads Requirement IDs (matching re) from each Repository's commit messages and attaches them
// to the Units and Components whose paths the citing commits touched; each entry records whether it was cited by
// pull requests, direct commits, or both.
func AttachRequirements(units []MapUnit, commits map[domain.RepositoryName][]domain.Commit, re *regexp.Regexp) {
	cited := map[domain.RepositoryName][]struct {
		ids   []domain.RequirementID
		files []string
		sha   string
		pr    int
		title string
	}{}
	for repo, cs := range commits {
		for _, c := range cs {
			var ids []domain.RequirementID
			for _, m := range re.FindAllString(c.Message, -1) {
				if id, err := domain.RequirementIDFrom(m); err == nil {
					ids = append(ids, id)
				}
			}
			if len(ids) > 0 {
				cited[repo] = append(cited[repo], struct {
					ids   []domain.RequirementID
					files []string
					sha   string
					pr    int
					title string
				}{ids, c.Files, c.SHA, c.PR, c.PRTitle})
			}
		}
	}
	entries := func(repo domain.RepositoryName, dir string) []domain.RequirementEntry {
		by := map[domain.RequirementID]map[string]bool{}
		direct := map[domain.RequirementID]bool{}
		prs := map[domain.RequirementID]map[int]bool{}
		hints := map[domain.RequirementID]struct {
			pr    int
			title string
		}{}
		for _, c := range cited[repo] {
			if !touches(c.files, dir) {
				continue
			}
			for _, id := range c.ids {
				if by[id] == nil {
					by[id] = map[string]bool{}
				}
				by[id][c.sha] = true
				if c.pr == 0 {
					direct[id] = true
				} else {
					if prs[id] == nil {
						prs[id] = map[int]bool{}
					}
					prs[id][c.pr] = true
					// The first citing pull request is the lowest-numbered one.
					if h, ok := hints[id]; !ok || c.pr < h.pr {
						hints[id] = struct {
							pr    int
							title string
						}{c.pr, c.title}
					}
				}
			}
		}
		out := []domain.RequirementEntry{}
		for id, shas := range by {
			e := domain.RequirementEntry{ID: id, Source: domain.CommitSource}
			for s := range shas {
				e.Commits = append(e.Commits, s)
			}
			sort.Strings(e.Commits)
			for n := range prs[id] {
				e.PullRequests = append(e.PullRequests, n)
			}
			sort.Ints(e.PullRequests)
			e.Hint = hints[id].title
			switch {
			case len(e.PullRequests) > 0 && direct[id]:
				e.Source = domain.MixedSource
			case len(e.PullRequests) > 0:
				e.Source = domain.PullRequestSource
			}
			out = append(out, e)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
		return out
	}
	for i := range units {
		u := &units[i]
		u.Requirements = entries(u.Repository, u.Path)
		for j := range u.Components {
			u.Components[j].Requirements = entries(u.Repository, path.Join(u.Path, u.Components[j].Path))
		}
	}
}

// LinkRequirements sets each Requirement entry's URL from the template, with the ID URL-escaped; an empty template
// leaves plain IDs. The template is validated at config load.
func LinkRequirements(units []MapUnit, template string) {
	if template == "" {
		return
	}
	link := func(rs []domain.RequirementEntry) {
		for i := range rs {
			// QueryEscape encodes every reserved character; its "+" for a space would read as a literal plus in a path.
			id := strings.ReplaceAll(url.QueryEscape(string(rs[i].ID)), "+", "%20")
			rs[i].URL = strings.Replace(template, "{id}", id, 1)
		}
	}
	for i := range units {
		link(units[i].Requirements)
		for j := range units[i].Components {
			link(units[i].Components[j].Requirements)
		}
	}
}
