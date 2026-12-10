// Package scan is the scan use case: it reads a Workspace's Repositories and writes the Map.
package scan

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"github.com/apoema/atlas/internal/core"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

// Deps are the adapters the use case needs, wired by the composition root.
type Deps struct {
	LoadWorkspace  func(dir string) (core.Workspace, error)
	OpenRepository func(dir string, name domain.RepositoryName) (ports.RepositoryView, error)
	ReadDescriptor func(ports.RepositoryView) (ports.Descriptor, error)
	ReadGlossary   func(ports.RepositoryView) []domain.GlossaryTerm
	// PullRequests lists merged pull requests; it errors when GitHub access is unavailable.
	PullRequests func(repo domain.RepositoryName, base string) ([]ports.PullRequest, error)
	// Extractors returns the Ecosystem Extractors plus the Workspace's Convention rules, sorted by stage.
	Extractors   func(rules []domain.ConventionRule) []ports.Extractor
	ReadPrevious func(dir string) []core.MapUnit
	WriteMap     func(dir string, repos []core.Repository, units []core.MapUnit, hist *core.History) error
}

// Run scans every Repository of the Workspace in wsDir found under root and writes the Map there.
func Run(root, wsDir string, log *slog.Logger, deps Deps) error {
	cfg, err := deps.LoadWorkspace(wsDir)
	if err != nil {
		return err
	}
	log.Info("scan started", "root", root, "workspace", wsDir)
	var facts []domain.UnitFact
	var repos []core.Repository
	var problems []string
	commits := map[domain.RepositoryName][]domain.Commit{}
	views := map[domain.RepositoryName]ports.RepositoryView{}
	viaPR, viaCommit, truncated := 0, 0, 0
	xs := deps.Extractors(cfg.Conventions)
	for _, name := range cfg.Repositories {
		dir := filepath.Join(root, name.Folder())
		if _, err := os.Stat(dir); err != nil {
			problems = append(problems, fmt.Sprintf("%s: no clone found under %s", name, root))
			continue
		}
		view, err := deps.OpenRepository(dir, name)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		desc, err := deps.ReadDescriptor(view)
		if err != nil {
			return err
		}
		views[name] = view
		knowledge := desc.Knowledge || slices.Contains(cfg.Knowledge, name)
		repo := core.Repository{Name: name, DefaultBranch: view.DefaultBranch(), SHA: view.SHA(), Knowledge: knowledge, Docs: ports.RootDocs(view)}
		if knowledge {
			repo.Glossary = deps.ReadGlossary(view)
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
					commits[name] = append(commits[name], domain.Commit{SHA: pr.MergeSHA, Message: pr.Title + "\n" + pr.Body, Files: pr.Files, PR: pr.Number})
				}
				viaPR++
			} else {
				log.Warn("pull request history unavailable; using commit messages, so its Requirement history is partial", "repository", name, "error", err)
				viaCommit++
			}
			history, ok := view.(ports.CommitHistory)
			if !ok {
				return fmt.Errorf("%s: %s cannot list commits", name, dir)
			}
			cs, err := history.Commits()
			if err != nil {
				return err
			}
			commits[name] = append(commits[name], cs...)
		}
		filtered := ports.Filtered(view, cfg.Exclude)
		for _, x := range xs {
			fx, err := x.Extract(filtered, facts)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", name, x.Name(), err)
			}
			facts = append(facts, fx...)
		}
	}
	// A partial Map would overwrite the last good one and drop profiles, so write nothing.
	if len(problems) > 0 {
		for _, p := range problems {
			log.Warn("repository could not be opened", "problem", p)
		}
		return fmt.Errorf("%d repositories could not be opened; Map left unchanged", len(problems))
	}
	sort.Slice(repos, func(i, j int) bool { return repos[i].Name < repos[j].Name })
	units := core.MergeFacts(facts, core.Classifier{Prefixes: cfg.InternalPrefixes, Orgs: cfg.InternalOrgs})
	prev := deps.ReadPrevious(wsDir)
	core.ApplyAliases(prev, units)
	for i := range units {
		if th, ok := views[units[i].Repository].(ports.TreeHasher); ok {
			units[i].TreeHash = th.TreeHash(units[i].Path)
		}
	}
	core.CarryProfiles(prev, units)
	var hist *core.History
	if cfg.RequirementPattern != nil {
		core.AttachRequirements(units, commits, cfg.RequirementPattern)
		hist = &core.History{Source: requirementSource(units, viaPR, viaCommit), Partial: viaCommit > 0 || truncated > 0}
	}
	if err := deps.WriteMap(wsDir, repos, units, hist); err != nil {
		return err
	}
	if err := writeLocalScanTime(wsDir); err != nil {
		return err
	}
	log.Info("scan completed", "repositories", len(repos), "units", len(units))
	return nil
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

// writeLocalScanTime records when a local-only Map was last scanned. A git-backed Map gets
// its freshness from the Map commit instead, so no always-changing file is left for CI to commit.
func writeLocalScanTime(dir string) error {
	if insideGitCheckout(dir) {
		return nil
	}
	stamp := time.Now().UTC().Format(time.RFC3339) + "\n"
	return os.WriteFile(filepath.Join(dir, ".atlas-scan"), []byte(stamp), 0o644)
}

func insideGitCheckout(dir string) bool {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}
