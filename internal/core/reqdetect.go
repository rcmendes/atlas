package core

import (
	"regexp"
	"sort"
	"strings"
)

// RequirementProposal is a requirements.pattern found in commit and pull request history.
type RequirementProposal struct {
	Pattern string
	// Matches of Total sampled messages cite an ID; Unmatched lists up to three that do not.
	Matches, Total int
	Examples       []string
	Unmatched      []string
}

var idShape = regexp.MustCompile(`(?i)\b([a-z][a-z0-9]+)-([a-z0-9]*[0-9][a-z0-9]*)\b`)

const minIDCitations = 3

// DetectRequirementPattern finds ID-shaped tokens (prefix-suffix, suffix holding a digit) that
// recur in msgs. Every prefix with at least minIDCitations messages and a tenth of the busiest
// prefix's count joins one case-insensitive pattern. Plain #123 numbers never match.
// shortcut: prefixes like utf-8 pass when they recur; the user confirms the proposal before it is written.
func DetectRequirementPattern(msgs []string) (RequirementProposal, bool) {
	count := map[string]int{}
	for _, m := range msgs {
		seen := map[string]bool{}
		for _, t := range idShape.FindAllStringSubmatch(m, -1) {
			if p := strings.ToLower(t[1]); len(t[2]) >= 2 && !seen[p] {
				seen[p] = true
				count[p]++
			}
		}
	}
	top := 0
	for _, n := range count {
		top = max(top, n)
	}
	var prefixes []string
	for p, n := range count {
		if n >= minIDCitations && n*10 >= top {
			prefixes = append(prefixes, regexp.QuoteMeta(p))
		}
	}
	if len(prefixes) == 0 {
		return RequirementProposal{}, false
	}
	sort.Strings(prefixes)
	pattern := `(?i)\b(?:` + strings.Join(prefixes, "|") + `)-[a-z0-9]*[0-9][a-z0-9]*\b`
	re := regexp.MustCompile(pattern)
	p := RequirementProposal{Pattern: pattern, Total: len(msgs)}
	seen := map[string]bool{}
	for _, m := range msgs {
		if ids := re.FindAllString(m, -1); len(ids) > 0 {
			p.Matches++
			if e := ids[0]; !seen[e] && len(p.Examples) < 5 {
				seen[e] = true
				p.Examples = append(p.Examples, e)
			}
		} else if len(p.Unmatched) < 3 {
			p.Unmatched = append(p.Unmatched, m)
		}
	}
	return p, true
}
