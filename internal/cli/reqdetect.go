package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/adapters/gitrepo"
	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

// historySample caps the commit subjects read per Repository; the newest are the most telling.
const historySample = 1000

// detectRequirementPattern samples default-branch commit subjects and merged pull request titles
// of the clones under root and proposes a requirements.pattern. remotes[i] is the remote URL of
// repos[i]; its clone is found by origin. Missing clones and unavailable GitHub access are
// skipped: detection is advice, never a reason to fail.
func detectRequirementPattern(root string, repos []domain.RepositoryName, remotes []string) (core.RequirementProposal, bool) {
	var msgs []string
	clones := clonesByOrigin(root)
	for i, name := range repos {
		if i >= len(remotes) {
			continue
		}
		dir, ok := clones[domain.RemoteIdentity(remotes[i])]
		if !ok {
			continue
		}
		view, err := gitrepo.Open(dir, name, nil)
		if err != nil {
			continue
		}
		if cs, err := view.Commits(); err == nil {
			for _, c := range cs[:min(len(cs), historySample)] {
				msgs = append(msgs, strings.SplitN(strings.TrimSpace(c.Message), "\n", 2)[0])
			}
		}
		if prs, _, err := pullRequests(name, view.DefaultBranch(), ""); err == nil {
			for _, pr := range prs {
				msgs = append(msgs, pr.Title)
			}
		}
		// Detection reads no file, so no cat-file process runs; a failed Close is skipped like other failures here.
		if err := view.Close(); err != nil {
			continue
		}
	}
	return core.DetectRequirementPattern(msgs)
}

func describeProposal(p core.RequirementProposal) string {
	s := fmt.Sprintf("requirements.pattern %s matches %d of %d sampled commits and pull requests (e.g. %s)", p.Pattern, p.Matches, p.Total, strings.Join(p.Examples, ", "))
	if len(p.Unmatched) > 0 {
		s += fmt.Sprintf("; %d stay unmatched (plain #123 numbers, other shapes), e.g. %q", p.Total-p.Matches, p.Unmatched)
	}
	return s
}

// writeRequirementPattern appends the confirmed pattern to workspace.yaml.
func writeRequirementPattern(wsDir, pattern string) error {
	file := filepath.Join(wsDir, "workspace.yaml")
	if raw, err := os.ReadFile(file); err == nil && regexp.MustCompile(`(?m)^requirements:`).Match(raw) {
		return fmt.Errorf("%s already has a requirements: section; add `pattern: %s` to it by hand", file, pattern)
	}
	block, err := yaml.Marshal(map[string]any{"requirements": map[string]string{"pattern": pattern}})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString("\n" + string(block))
	return err
}
