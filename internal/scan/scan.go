// Package scan is the scan use case: it reads a Workspace's Repositories and writes the Map.
package scan

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// Deps are the adapters the use case needs, wired by the composition root.
type Deps struct {
	LoadWorkspace    func(dir string) (core.Workspace, error)
	OpenRepository   func(dir string, name domain.RepositoryName, exclude []string) (ports.RepositoryView, error)
	ReadDescriptor   func(ports.RepositoryView) (ports.Descriptor, error)
	ReadGlossary     func(ports.RepositoryView) []domain.GlossaryTerm
	ReadProductAreas func(ports.RepositoryView) []domain.ProductArea
	// PullRequests lists merged pull requests; it errors when GitHub access is unavailable.
	PullRequests func(repo domain.RepositoryName, base string) ([]ports.PullRequest, error)
	// Extractors returns the Ecosystem Extractors plus the Workspace's Convention rules, sorted by stage.
	Extractors   func(rules []domain.ConventionRule) []ports.Extractor
	ReadPrevious func(dir string) []core.MapUnit
	WriteMap     func(dir string, repos []core.Repository, units []core.MapUnit, hist *core.History) error
	// WriteScanTime records scan freshness for a local-only Map; nil means freshness is not recorded.
	WriteScanTime func(dir, root string) error
}

// RepositorySummary is one Repository's scan outcome for a person reading the terminal summary.
type RepositorySummary struct {
	Name           domain.RepositoryName
	Units          int
	Components     int
	Warnings       []string
	ZeroUnitReason string
}

// Summary is the scan outcome rendered for people; structured logs remain the machine interface.
type Summary struct {
	Repositories        []RepositorySummary
	UnitsMissingProfile int
	// EntryPoints counts contract Entry points by Interface kind, and command Entry points under "command".
	EntryPoints map[domain.InterfaceKind]int
	// Enrichment is workspace.yaml's enrichment block, so the next step names the right mode.
	Enrichment core.Enrichment
}

// Run scans every Repository of the Workspace in wsDir found under root and writes the Map there.
func Run(root, wsDir string, log *slog.Logger, deps Deps) error {
	_, err := RunWithSummary(root, wsDir, log, deps)
	return err
}

// RunWithSummary is Run plus the per-Repository outcome a terminal UI renders.
func RunWithSummary(root, wsDir string, log *slog.Logger, deps Deps) (summary Summary, err error) {
	cfg, err := deps.LoadWorkspace(wsDir)
	if err != nil {
		return Summary{}, err
	}
	log.Info("scan started", "root", root, "workspace", wsDir)
	var facts []domain.UnitFact
	var areas []domain.ProductArea
	var repos []core.Repository
	var problems []string
	commits := map[domain.RepositoryName][]domain.Commit{}
	views := map[domain.RepositoryName]ports.RepositoryView{}
	viaPR, viaCommit, truncated := 0, 0, 0
	xs := deps.Extractors(cfg.Conventions)
	rows := make([]RepositorySummary, len(cfg.Repositories))
	rowOf := map[domain.RepositoryName]int{}
	for i, name := range cfg.Repositories {
		rows[i].Name = name
		rowOf[name] = i
	}
	for _, name := range cfg.Repositories {
		dir := filepath.Join(root, name.Folder())
		if _, err := os.Stat(dir); err != nil {
			problems = append(problems, fmt.Sprintf("%s: no clone found under %s", name, root))
			rows[rowOf[name]].ZeroUnitReason = "not cloned"
			continue
		}
		ex := cfg.Exclude
		mapFolder, _ := mapFolderIn(dir, wsDir)
		if mapFolder != "" {
			ex = append(slices.Clone(cfg.Exclude), mapFolder)
		}
		view, err := deps.OpenRepository(dir, name, ex)
		if err != nil {
			problems = append(problems, err.Error())
			rows[rowOf[name]].Warnings = append(rows[rowOf[name]].Warnings, err.Error())
			continue
		}
		desc, err := deps.ReadDescriptor(view)
		if err != nil {
			return Summary{}, err
		}
		views[name] = view
		knowledge := desc.Knowledge || slices.Contains(cfg.Knowledge, name)
		repo := core.Repository{Name: name, DefaultBranch: view.DefaultBranch(), SHA: view.SHA(), Knowledge: knowledge, Docs: ports.RootDocs(view), DocHashes: ports.RootDocHashes(view), Skipped: skippedGroups(view.Files(), ex, mapFolder)}
		if rm, ok := view.(ports.Remoter); ok {
			repo.WebBase = core.WebBase(rm.Remote())
		}
		if knowledge {
			repo.Glossary = deps.ReadGlossary(view)
			areas = append(areas, deps.ReadProductAreas(view)...)
		}
		repos = append(repos, repo)
		facts = append(facts, desc.Facts...)
		if cfg.RequirementPattern != nil {
			// Pull request titles and bodies are read when GitHub access works; default-branch commit
			// messages are always read too, so IDs cited only by direct pushes are not lost.
			if prs, err := deps.PullRequests(name, view.DefaultBranch()); err == nil {
				for _, pr := range prs {
					if pr.FilesTruncated {
						truncated++
					}
					commits[name] = append(commits[name], mappedCommits([]domain.Commit{{SHA: pr.MergeSHA, Message: pr.Title + "\n" + pr.Body, Files: pr.Files, PR: pr.Number, PRTitle: pr.Title}}, ex)...)
				}
				viaPR++
			} else {
				log.Warn("pull request history unavailable; using commit messages, so its Requirement history is partial", "repository", name, "error", err)
				rows[rowOf[name]].Warnings = append(rows[rowOf[name]].Warnings, "pull request history unavailable; using commit messages")
				viaCommit++
			}
			history, ok := view.(ports.CommitHistory)
			if !ok {
				return Summary{}, fmt.Errorf("%s: %s cannot list commits", name, dir)
			}
			cs, err := history.Commits()
			if err != nil {
				return Summary{}, err
			}
			commits[name] = append(commits[name], mappedCommits(cs, ex)...)
		}
		filtered := ports.Filtered(view, ex)
		for _, x := range xs {
			fx, err := x.Extract(filtered, facts)
			var warns ports.Warnings
			if errors.As(err, &warns) {
				for _, w := range warns {
					log.Warn("contract skipped", "repository", name, "extractor", x.Name(), "problem", w)
				}
				rows[rowOf[name]].Warnings = append(rows[rowOf[name]].Warnings, warns...)
				err = nil
			}
			if err != nil {
				return Summary{}, fmt.Errorf("%s: %s: %w", name, x.Name(), err)
			}
			facts = append(facts, fx...)
		}
	}
	sort.Slice(repos, func(i, j int) bool { return repos[i].Name < repos[j].Name })
	facts = append(facts, core.InferDomainFacts(facts, areas)...)
	units := core.MergeFacts(facts, core.Classifier{Prefixes: cfg.InternalPrefixes, Orgs: cfg.InternalOrgs})
	prev := deps.ReadPrevious(wsDir)
	core.ApplyAliases(prev, units)
	for i := range units {
		if th, ok := views[units[i].Repository].(ports.TreeHasher); ok {
			units[i].TreeHash = th.TreeHash(units[i].Path)
		}
	}
	var terms []domain.GlossaryTerm
	for _, r := range repos {
		terms = append(terms, r.Glossary...)
	}
	core.CarryProfiles(prev, units, core.GlossaryHash(terms))
	core.LinkEntryPoints(units, repos)
	summary.Repositories = rows
	summary.EntryPoints = map[domain.InterfaceKind]int{}
	unlinked := map[domain.RepositoryName]bool{}
	for _, u := range units {
		for _, e := range u.EntryPoints {
			if e.Interface != nil {
				summary.EntryPoints[e.Interface.Kind]++
			} else if e.Kind == domain.CommandEntry {
				summary.EntryPoints["command"]++
			}
			if e.URL == "" {
				unlinked[u.Repository] = true
			}
		}
	}
	for name := range unlinked {
		const note = "no links (unknown host or no remote)"
		log.Info("entry points have no links", "repository", name, "problem", note)
		rows[rowOf[name]].Warnings = append(rows[rowOf[name]].Warnings, note)
	}
	summary.Enrichment = cfg.Enrichment
	for _, u := range units {
		i, ok := rowOf[u.Repository]
		if !ok {
			continue
		}
		summary.Repositories[i].Units++
		summary.Repositories[i].Components += len(u.Components)
		if core.ProfileProblem(u) == "missing" {
			summary.UnitsMissingProfile++
		}
	}
	for i := range summary.Repositories {
		if summary.Repositories[i].Units == 0 && summary.Repositories[i].ZeroUnitReason == "" {
			summary.Repositories[i].ZeroUnitReason = zeroUnitReason(views[summary.Repositories[i].Name], cfg.Exclude)
		}
	}
	// A partial Map would overwrite the last good one and drop profiles, so write nothing.
	if len(problems) > 0 {
		for _, p := range problems {
			log.Warn("repository could not be opened", "problem", p)
		}
		return summary, fmt.Errorf("%d repositories could not be opened; Map left unchanged", len(problems))
	}
	var hist *core.History
	if cfg.RequirementPattern != nil {
		core.AttachRequirements(units, commits, cfg.RequirementPattern)
		core.LinkRequirements(units, cfg.RequirementURL)
		hist = &core.History{Source: requirementSource(units, viaPR, viaCommit), Partial: viaCommit > 0 || truncated > 0}
	}
	if err := deps.WriteMap(wsDir, repos, units, hist); err != nil {
		return summary, err
	}
	if deps.WriteScanTime != nil {
		if err := deps.WriteScanTime(wsDir, root); err != nil {
			return summary, err
		}
	}
	log.Info("scan completed", "repositories", len(repos), "units", len(units))
	return summary, nil
}

// skippedGroups lists, sorted, each folder or exclude entry that hid at least one of files, with its rule.
// The Map's own folder is not reported: it is Atlas's output, not something a maintainer excluded.
func skippedGroups(files, exclude []string, mapFolder string) []core.SkippedGroup {
	seen := map[core.SkippedGroup]bool{}
	var out []core.SkippedGroup
	for _, f := range files {
		m, ok := ports.SkipMatch(f, exclude)
		if !ok || (mapFolder != "" && m.Rule == ports.RuleExclude && m.Group == mapFolder) {
			continue
		}
		g := core.SkippedGroup{Path: m.Group, Rule: m.Rule}
		if !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Rule < out[j].Rule
	})
	return out
}

// zeroUnitReason explains an open Repository that yielded no Unit. Exclusion wins over recognition:
// a recognised ecosystem manifest hidden by Workspace exclusions is actionable as an excluded path.
func zeroUnitReason(view ports.RepositoryView, exclude []string) string {
	if view == nil {
		return "not cloned"
	}
	recognised := func(files []string) int {
		n := 0
		for _, file := range files {
			switch path.Base(file) {
			case "Cargo.toml", "go.mod", "package.json", "pubspec.yaml", "tauri.conf.json":
				n++
			}
		}
		return n
	}
	if recognised(view.Files()) == 0 {
		return "no recognised manifest"
	}
	if recognised(ports.Filtered(view, exclude).Files()) == 0 {
		return "excluded path"
	}
	return "no recognised manifest"
}

// mappedCommits drops files Atlas never maps from Requirement citations, and drops commits left
// with no mapped file. The Map folder itself is one of those files when it lives in the Repository.
func mappedCommits(cs []domain.Commit, exclude []string) []domain.Commit {
	out := make([]domain.Commit, 0, len(cs))
	for _, c := range cs {
		files := make([]string, 0, len(c.Files))
		for _, f := range c.Files {
			if !ports.Skipped(f, exclude) {
				files = append(files, f)
			}
		}
		if len(files) == 0 {
			continue
		}
		c.Files = files
		out = append(out, c)
	}
	return out
}

// mapFolderIn returns the Workspace folder's path relative to a Repository dir when the Map lives
// inside that Repository; commits touching only the Map must not move the Repository's scanned SHA.
func mapFolderIn(repoDir, wsDir string) (string, bool) {
	repo, err1 := filepath.EvalSymlinks(repoDir)
	ws, err2 := filepath.EvalSymlinks(wsDir)
	if err1 != nil || err2 != nil {
		return "", false
	}
	rel, err := filepath.Rel(repo, ws)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// requirementSource reports where the attached Requirement entries came from: `mixed` means both citation
// kinds appear, at entry or history level. With no citations it falls back to which readers ran — pull
// request access is the headline source, commit messages the fallback when it is unavailable.
func requirementSource(units []core.MapUnit, viaPR, viaCommit int) domain.RequirementSource {
	sawCommit, sawPR := false, false
	for _, u := range units {
		for _, r := range u.Requirements {
			sawCommit = sawCommit || r.Source == domain.CommitSource || r.Source == domain.MixedSource
			sawPR = sawPR || r.Source == domain.PullRequestSource || r.Source == domain.MixedSource
		}
		for _, c := range u.Components {
			for _, r := range c.Requirements {
				sawCommit = sawCommit || r.Source == domain.CommitSource || r.Source == domain.MixedSource
				sawPR = sawPR || r.Source == domain.PullRequestSource || r.Source == domain.MixedSource
			}
		}
	}
	switch {
	case sawCommit && sawPR:
		return domain.MixedSource
	case sawPR:
		return domain.PullRequestSource
	case sawCommit:
		return domain.CommitSource
	case viaPR > 0 && viaCommit > 0:
		return domain.MixedSource
	case viaPR > 0:
		return domain.PullRequestSource
	default:
		return domain.CommitSource
	}
}
