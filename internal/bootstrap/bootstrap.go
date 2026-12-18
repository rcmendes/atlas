// Package bootstrap discovers a folder of git clones and renders an initial workspace.yaml.
package bootstrap

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/core"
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
	// Owners are the Git owners of the discovered remotes, sorted; a remote with no git host has none.
	Owners    []domain.GitOwner
	Knowledge []KnowledgeCandidate
}

// Result describes a write attempt.
type Result struct {
	Discovery Discovery
	Path      string
	Diff      string
	Unchanged bool
	// Missing lists the listed Repositories Update found no clone for; they stay in the file.
	Missing []domain.RepositoryName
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
	d.Owners = inferOwners(d.Repositories)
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

// inferOwners returns each remote's host plus full namespace path, so GitLab subgroups are kept.
func inferOwners(repos []Repository) []domain.GitOwner {
	var owners []domain.GitOwner
	for _, r := range repos {
		owner, err := domain.GitOwnerOfRemote(r.Remote)
		if err != nil {
			continue // a file:// or local-path remote names no git host, so it has no Git owner
		}
		if !slices.Contains(owners, owner) {
			owners = append(owners, owner)
		}
	}
	slices.Sort(owners)
	return owners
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
	b.WriteString("# Generated by atlas setup. Review it before the first scan.\n")
	b.WriteString("# A Workspace profile lists its Core Repositories and the Git owners it counts as its own.\n")
	if len(d.Knowledge) != 0 {
		b.WriteString("# Entries marked knowledge are proposed Knowledge repositories (PRD, glossary, ADRs);\n")
		b.WriteString("# review them before relying on Enrichment.\n")
	}
	b.WriteString("profiles:\n  - name: default\n    core:\n")
	for _, r := range d.Repositories {
		b.WriteString(coreEntry("      - ", r.Remote, d))
	}
	if len(d.Owners) != 0 {
		b.WriteString("    owners:\n")
		for _, o := range d.Owners {
			b.WriteString("      - " + yamlScalar(string(o)) + "\n")
		}
	} else {
		b.WriteString("    # owners: [git.example.com/your-group]\n")
	}
	b.WriteString("    # prefixes: [your-prefix-]\n")
	b.WriteString("\n# Optional: recognize Requirement IDs in commits and pull requests.\n")
	b.WriteString("# requirements:\n#   pattern: 'REQ-\\d+'\n")
	b.WriteString("\n# API-mode Enrichment (atlas enrich) needs only ANTHROPIC_API_KEY; these are the\n# defaults. Uncomment a line to override it.\n")
	b.WriteString("# enrichment:\n#   provider: anthropic\n#   model: " + core.DefaultEnrichmentModel + "\n#   api_key_env: ANTHROPIC_API_KEY\n")
	return b.String()
}

// coreEntry renders one Core Repository list item; prefix is the item's indentation plus "- ".
// A Knowledge candidate gets its flag on a second line, marked as a heuristic proposal.
func coreEntry(prefix, remote string, d Discovery) string {
	entry := prefix + "url: " + yamlScalar(remote) + "\n"
	for _, k := range d.Knowledge {
		if k.Remote == remote {
			entry += strings.Repeat(" ", len(prefix)) + "knowledge: true # proposed: " + strings.Join(k.Indicators, ", ") + "\n"
		}
	}
	return entry
}

func knowledgeBlock(d Discovery) string {
	var b strings.Builder
	b.WriteString("# Knowledge repositories hold the PRD, glossary and ADRs. Atlas detected\n")
	b.WriteString("# the candidate(s) below; review them before relying on Enrichment.\n")
	b.WriteString("knowledge:\n")
	for _, k := range d.Knowledge {
		b.WriteString("  - " + yamlScalar(k.Remote) + "\n")
	}
	return b.String()
}

// merge adds the discovered Repositories that existing does not list yet, each as a new line
// after its last entry, and proposes internal and knowledge only when those keys are absent.
// Every other byte, comments included, is kept. missing lists entries with no discovered clone.
func merge(existing []byte, d Discovery) (merged []byte, missing []domain.RepositoryName, err error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(existing, &doc); err != nil {
		return nil, nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil, errors.New("not a YAML mapping")
	}
	keys := map[string]*yaml.Node{}
	for top, i := doc.Content[0], 0; i+1 < len(top.Content); i += 2 {
		keys[top.Content[i].Value] = top.Content[i+1]
	}
	if profiles := keys["profiles"]; profiles != nil {
		return mergeProfiles(existing, profiles, d)
	}
	repos := keys["repositories"]
	if repos == nil || repos.Kind != yaml.SequenceNode || len(repos.Content) == 0 {
		return nil, nil, errors.New("repositories: must list at least one remote URL")
	}
	listed := map[domain.RepositoryName]bool{}
	for _, n := range repos.Content {
		if name, err := domain.RepositoryNameOfRemote(n.Value); err == nil {
			listed[name] = true
		}
	}
	found := map[domain.RepositoryName]bool{}
	var add []string
	for _, r := range d.Repositories {
		found[r.Name] = true
		if !listed[r.Name] {
			add = append(add, yamlScalar(r.Remote))
		}
	}
	for _, n := range repos.Content {
		if name, err := domain.RepositoryNameOfRemote(n.Value); err == nil && !found[name] {
			missing = append(missing, name)
		}
	}
	lines := strings.SplitAfter(string(existing), "\n")
	if len(add) != 0 {
		// shortcut: a flow list ([a, b]) is not edited in place; setup never writes one.
		if repos.Style&yaml.FlowStyle != 0 {
			return nil, missing, fmt.Errorf("repositories: is a [flow] list; make it one remote per line, or add %s by hand", strings.Join(add, ", "))
		}
		last := repos.Content[len(repos.Content)-1]
		at := last.Line - 1
		if !strings.HasSuffix(lines[at], "\n") {
			lines[at] += "\n"
		}
		// New entries copy the last entry's indentation, for example "  - ".
		indent := lines[at][:last.Column-1]
		for i := range add {
			add[i] = indent + add[i] + "\n"
		}
		lines = append(lines[:at+1], append(add, lines[at+1:]...)...)
	}
	out := strings.Join(lines, "")
	if keys["knowledge"] == nil && len(d.Knowledge) != 0 {
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		out += "\n" + knowledgeBlock(d)
	}
	return []byte(out), missing, nil
}

// mergeProfiles is merge for the profiles form: a Repository is listed when any Workspace profile
// lists it, and new clones join the core list of the only profile, after its last entry.
func mergeProfiles(existing []byte, profiles *yaml.Node, d Discovery) (merged []byte, missing []domain.RepositoryName, err error) {
	if profiles.Kind != yaml.SequenceNode || len(profiles.Content) == 0 {
		return nil, nil, errors.New("profiles: must list at least one Workspace profile")
	}
	listed := map[domain.RepositoryName]bool{}
	var order []domain.RepositoryName
	for _, p := range profiles.Content {
		core := mappingValue(p, "core")
		if core == nil {
			continue
		}
		for _, item := range core.Content {
			url := mappingValue(item, "url")
			if url == nil {
				continue
			}
			if name, err := domain.RepositoryNameOfRemote(url.Value); err == nil && !listed[name] {
				listed[name] = true
				order = append(order, name)
			}
		}
	}
	found := map[domain.RepositoryName]bool{}
	var add []string
	for _, r := range d.Repositories {
		found[r.Name] = true
		if !listed[r.Name] {
			add = append(add, r.Remote)
		}
	}
	for _, name := range order {
		if !found[name] {
			missing = append(missing, name)
		}
	}
	if len(add) == 0 {
		return existing, missing, nil
	}
	byHand := make([]string, len(add))
	for i, remote := range add {
		byHand[i] = yamlScalar(remote)
	}
	if len(profiles.Content) != 1 {
		return nil, missing, fmt.Errorf("profiles: setup cannot tell which Workspace profile should list a new clone; add %s by hand", strings.Join(byHand, ", "))
	}
	core := mappingValue(profiles.Content[0], "core")
	lines := strings.SplitAfter(string(existing), "\n")
	// shortcut: only a block core list whose items start on their "- " line is edited in place; setup writes only that.
	var prefix string
	if core != nil && core.Kind == yaml.SequenceNode && core.Style&yaml.FlowStyle == 0 && len(core.Content) != 0 {
		last := core.Content[len(core.Content)-1]
		prefix = lines[last.Line-1][:last.Column-1]
	}
	if !strings.HasSuffix(prefix, "- ") {
		return nil, missing, fmt.Errorf("profiles[0].core: is not a one-entry-per-line list; add %s by hand", strings.Join(byHand, ", "))
	}
	at := lastLine(core) - 1
	if !strings.HasSuffix(lines[at], "\n") {
		lines[at] += "\n"
	}
	entries := make([]string, len(add))
	for i, remote := range add {
		entries[i] = coreEntry(prefix, remote, d)
	}
	lines = append(lines[:at+1], append(entries, lines[at+1:]...)...)
	return []byte(strings.Join(lines, "")), missing, nil
}

// mappingValue returns the value under key when n is a YAML mapping that has it, and nil otherwise.
func mappingValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// lastLine is the last line any part of n sits on, so an entry spanning several lines is passed whole.
func lastLine(n *yaml.Node) int {
	line := n.Line
	for _, c := range n.Content {
		line = max(line, lastLine(c))
	}
	return line
}

func yamlScalar(s string) string {
	if s == "" || strings.ContainsAny(s, "\t\n\r") || strings.Contains(s, " #") || strings.HasPrefix(s, "-") || strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	return s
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
	d.Owners = inferOwners(d.Repositories)
	return d, nil
}

// Update discovers the clones under root and writes workspace.yaml under workspace; on a
// re-run an existing workspace.yaml is merged, not replaced. Only
// clones it does not list yet are added; listed Repositories with no clone under root are
// kept and reported in Result.Missing. A missing file is written fresh.
func Update(root, workspace string) (Result, error) {
	d, err := Discover(root)
	if err != nil {
		return Result{}, err
	}
	if len(d.Repositories) == 0 {
		return Result{Discovery: d}, fmt.Errorf("no git repositories with an origin remote found under %s", root)
	}
	return updateDiscovery(d, workspace, true)
}

// UpdateRepository is Update for the single Repository at dir. Other listed Repositories are
// siblings added by hand, not clones under dir, so none is reported missing.
func UpdateRepository(dir, workspace string) (Result, error) {
	d, err := DiscoverRepository(dir)
	if err != nil {
		return Result{}, err
	}
	return updateDiscovery(d, workspace, false)
}

func updateDiscovery(d Discovery, workspace string, reportMissing bool) (Result, error) {
	path := filepath.Join(workspace, "workspace.yaml")
	existing, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return writeDiscovery(d, workspace)
	}
	result := Result{Discovery: d, Path: path}
	if err != nil {
		return result, fmt.Errorf("read %s: %w", path, err)
	}
	merged, missing, err := merge(existing, d)
	if reportMissing {
		result.Missing = missing
	}
	if err != nil {
		return result, fmt.Errorf("cannot update %s: %w", path, err)
	}
	if string(merged) == string(existing) {
		result.Unchanged = true
		return result, nil
	}
	result.Diff = UnifiedDiff(string(existing), string(merged), "existing", "updated")
	if err := os.WriteFile(path, merged, 0o644); err != nil {
		return result, fmt.Errorf("write %s: %w", path, err)
	}
	return result, nil
}

func writeDiscovery(d Discovery, workspace string) (Result, error) {
	path := filepath.Join(workspace, "workspace.yaml")
	result := Result{Discovery: d, Path: path}
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		return result, err
	}
	if err := os.WriteFile(path, []byte(Render(d)), 0o644); err != nil {
		return result, fmt.Errorf("write %s: %w", path, err)
	}
	return result, nil
}
