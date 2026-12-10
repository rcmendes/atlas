// Package bootstrap discovers a folder of git clones and renders an initial workspace.yaml.
package bootstrap

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/domain"
)

// Repository is one clone discovered directly under the root.
type Repository struct {
	Folder string
	Remote string
	Name   domain.RepositoryName
}

// Skipped is a folder directly under the root that cannot become a Repository entry.
type Skipped struct {
	Folder, Reason string
}

// KnowledgeCandidate is a Repository that looks like it holds product knowledge.
type KnowledgeCandidate struct {
	Remote     string
	Indicators []string
}

// Discovery is everything init learned from the folder of clones.
type Discovery struct {
	Repositories []Repository
	Skipped      []Skipped
	InternalOrgs []string
	// OrgCount and RemoteCount explain the inference to the user.
	OrgCount, RemoteCount int
	Knowledge             []KnowledgeCandidate
}

// Result describes a write attempt.
type Result struct {
	Discovery Discovery
	Path      string
	Diff      string
	Unchanged bool
}

// ExistsError reports that workspace.yaml already exists and was not overwritten.
type ExistsError struct{ Path string }

func (e ExistsError) Error() string {
	return fmt.Sprintf("%s already exists (use --force to overwrite)", e.Path)
}

// Discover inspects the folders exactly one level below root. It uses git itself so worktrees
// and non-standard .git layouts are treated the same way git treats them.
func Discover(root string) (Discovery, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return Discovery{}, fmt.Errorf("read --root: %w", err)
	}
	var d Discovery
	seen := map[string]string{}
	for _, entry := range entries {
		folder := entry.Name()
		dir := filepath.Join(root, folder)
		if info, statErr := os.Stat(dir); statErr != nil || !info.IsDir() {
			continue
		}
		if !isGitTopLevel(dir) {
			d.Skipped = append(d.Skipped, Skipped{folder, "not a git repository"})
			continue
		}
		remote, err := gitOutput(dir, "remote", "get-url", "origin")
		if err != nil || strings.TrimSpace(remote) == "" {
			d.Skipped = append(d.Skipped, Skipped{folder, "no origin remote"})
			continue
		}
		remote = strings.TrimSpace(remote)
		name, err := domain.RepositoryNameOfRemote(remote)
		if err != nil {
			d.Skipped = append(d.Skipped, Skipped{folder, "origin remote is not a valid repository URL"})
			continue
		}
		key := string(name)
		if first, ok := seen[key]; ok {
			d.Skipped = append(d.Skipped, Skipped{folder, "duplicate of " + first})
			continue
		}
		seen[key] = folder
		repo := Repository{Folder: folder, Remote: remote, Name: name}
		d.Repositories = append(d.Repositories, repo)
		if indicators := knowledgeIndicators(dir); len(indicators) != 0 {
			d.Knowledge = append(d.Knowledge, KnowledgeCandidate{Remote: remote, Indicators: indicators})
		}
	}
	d.InternalOrgs, d.OrgCount, d.RemoteCount = inferOrg(d.Repositories)
	return d, nil
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	return string(out), err
}

func isGitTopLevel(dir string) bool {
	out, err := gitOutput(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return false
	}
	return samePath(strings.TrimSpace(out), dir)
}

func samePath(a, b string) bool {
	clean := func(p string) string {
		abs, err := filepath.Abs(p)
		if err == nil {
			p = abs
		}
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			p = resolved
		}
		return filepath.Clean(p)
	}
	return clean(a) == clean(b)
}

func inferOrg(repos []Repository) ([]string, int, int) {
	counts := map[string]int{}
	for _, r := range repos {
		org, _, _ := strings.Cut(string(r.Name), "/")
		counts[org]++
	}
	orgs := make([]string, 0, len(counts))
	for org := range counts {
		orgs = append(orgs, org)
	}
	sort.Strings(orgs)
	for _, org := range orgs {
		if counts[org]*2 > len(repos) {
			return []string{org}, counts[org], len(repos)
		}
	}
	return nil, 0, len(repos)
}

// knowledgeIndicators looks for shallow, strong signs of a Knowledge repository. Because the
// result is always reported to the user, a false positive costs a review rather than a silent wrong scan.
func knowledgeIndicators(dir string) []string {
	var prd, glossary, adr, descriptor bool
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return nil
		}
		if path != dir && len(strings.Split(rel, string(filepath.Separator))) > 4 {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		base := strings.ToLower(entry.Name())
		if entry.IsDir() {
			switch base {
			case ".git", "vendor", "node_modules":
				return filepath.SkipDir
			case "adr", "adrs":
				adr = true
			case "prd", "prds":
				prd = true
			}
			return nil
		}
		switch {
		case base == ".atlas.yaml" && rel == ".atlas.yaml":
			if raw, readErr := os.ReadFile(path); readErr == nil {
				var doc struct {
					Knowledge bool `yaml:"knowledge"`
				}
				if yaml.Unmarshal(raw, &doc) == nil && doc.Knowledge {
					descriptor = true
				}
			}
		case base == "glossary.md" || base == "glossary.yaml" || base == "glossary.yml":
			glossary = true
		case strings.HasPrefix(base, "prd") && (strings.HasSuffix(base, ".md") || strings.HasSuffix(base, ".markdown") || strings.HasSuffix(base, ".txt")):
			prd = true
		}
		return nil
	})
	var out []string
	if prd {
		out = append(out, "PRD")
	}
	if glossary {
		out = append(out, "glossary")
	}
	if adr {
		out = append(out, "ADR folder")
	}
	if descriptor {
		out = append(out, "descriptor knowledge flag")
	}
	return out
}

// Render returns deterministic workspace.yaml content. Knowledge candidates are active but
// visibly marked as heuristic proposals for review, never silent configuration.
func Render(d Discovery) string {
	var b strings.Builder
	b.WriteString("# Generated by atlas init. Review it before the first scan.\n")
	b.WriteString("repositories:\n")
	for _, r := range d.Repositories {
		b.WriteString("  - ")
		b.WriteString(yamlScalar(r.Remote))
		b.WriteByte('\n')
	}
	if len(d.InternalOrgs) != 0 {
		b.WriteString("internal:\n  git_orgs: [")
		b.WriteString(strings.Join(d.InternalOrgs, ", "))
		b.WriteString("]\n")
	} else {
		b.WriteString("# internal:\n#   prefixes: [your-prefix-]\n#   git_orgs: [your-org]\n")
	}
	if len(d.Knowledge) != 0 {
		b.WriteString("\n# Knowledge repositories hold the PRD, glossary and ADRs. Atlas detected\n")
		b.WriteString("# the candidate(s) below; review them before relying on Enrichment.\n")
		b.WriteString("knowledge:\n")
		for _, k := range d.Knowledge {
			b.WriteString("  - ")
			b.WriteString(yamlScalar(k.Remote))
			b.WriteString("\n")
		}
	}
	b.WriteString("\n# Optional: recognize Requirement IDs in commits and pull requests.\n")
	b.WriteString("# requirements:\n#   pattern: 'REQ-\\d+'\n")
	b.WriteString("\n# Optional: headless API-mode Enrichment.\n")
	b.WriteString("# enrichment:\n#   provider: anthropic\n#   model: claude-sonnet-4-5\n#   api_key_env: ANTHROPIC_API_KEY\n")
	return b.String()
}

func yamlScalar(s string) string {
	if s == "" || strings.ContainsAny(s, "\t\n\r") || strings.Contains(s, " #") || strings.HasPrefix(s, "-") || strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	return s
}

// Write discovers root and writes workspace.yaml under workspace. An existing different file is
// never overwritten unless force is true; its unified diff is returned in Result.Diff.
func Write(root, workspace string, force bool) (Result, error) {
	d, err := Discover(root)
	if err != nil {
		return Result{}, err
	}
	if len(d.Repositories) == 0 {
		return Result{Discovery: d}, fmt.Errorf("no git repositories with an origin remote found under %s", root)
	}
	return writeDiscovery(d, workspace, force)
}

// DiscoverRepository describes the single git repository at dir, for a mono-repo Workspace.
func DiscoverRepository(dir string) (Discovery, error) {
	remote, err := gitOutput(dir, "remote", "get-url", "origin")
	if err != nil || strings.TrimSpace(remote) == "" {
		return Discovery{}, fmt.Errorf("%s has no origin remote; add one (git remote add origin <url>) so the Repository can be named", dir)
	}
	remote = strings.TrimSpace(remote)
	name, err := domain.RepositoryNameOfRemote(remote)
	if err != nil {
		return Discovery{}, fmt.Errorf("origin remote of %s is not a valid repository URL: %w", dir, err)
	}
	d := Discovery{Repositories: []Repository{{Folder: filepath.Base(dir), Remote: remote, Name: name}}}
	d.InternalOrgs, d.OrgCount, d.RemoteCount = inferOrg(d.Repositories)
	return d, nil
}

// WriteRepository writes workspace.yaml for the single repository at dir.
func WriteRepository(dir, workspace string, force bool) (Result, error) {
	d, err := DiscoverRepository(dir)
	if err != nil {
		return Result{}, err
	}
	return writeDiscovery(d, workspace, force)
}

func writeDiscovery(d Discovery, workspace string, force bool) (Result, error) {
	content := Render(d)
	path := filepath.Join(workspace, "workspace.yaml")
	result := Result{Discovery: d, Path: path}
	if existing, err := os.ReadFile(path); err == nil {
		if string(existing) == content {
			result.Unchanged = true
			return result, nil
		}
		if !force {
			result.Diff = UnifiedDiff(string(existing), content, "existing", "proposed")
			return result, ExistsError{Path: path}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, fmt.Errorf("read %s: %w", path, err)
	}
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		return result, err
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return result, fmt.Errorf("write %s: %w", path, err)
	}
	return result, nil
}
