// Package scan is the scan use case: it reads a Workspace's Repositories and writes the Map.
package scan

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/apoema/atlas/internal/config"
	"github.com/apoema/atlas/internal/core"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/mapwriter"
	"github.com/apoema/atlas/internal/ports"
)

// Deps are the adapters the use case needs, wired by the composition root.
type Deps struct {
	OpenRepository func(dir string, name domain.RepositoryName) (ports.RepositoryView, error)
	ReadDescriptor func(ports.RepositoryView) (ports.Descriptor, error)
	ReadGlossary   func(ports.RepositoryView) []domain.GlossaryTerm
	// PullRequests lists merged pull requests; it errors when GitHub access is unavailable.
	PullRequests func(repo domain.RepositoryName, base string) ([]ports.PullRequest, error)
	// Extractors returns the Ecosystem Extractors plus the Workspace's Convention rules, sorted by stage.
	Extractors   func(rules []domain.ConventionRule) []ports.Extractor
	ReadPrevious func(dir string) []core.MapUnit
	WriteMap     func(dir string, repos []mapwriter.Repository, units []core.MapUnit, hist *mapwriter.History) error
}

// Run scans every Repository of cfg found under root and writes the Map into wsDir.
// It reports missing Repositories and extractor problems on stderr.
func Run(cfg config.Workspace, root, wsDir string, stderr io.Writer, deps Deps) error {
	var facts []domain.UnitFact
	var repos []mapwriter.Repository
	var missing []string
	commits := map[domain.RepositoryName][]domain.Commit{}
	views := map[domain.RepositoryName]ports.RepositoryView{}
	viaPR, viaCommit := 0, 0
	xs := deps.Extractors(cfg.Conventions)
	for _, name := range cfg.Repositories {
		dir := filepath.Join(root, name.Folder())
		if _, err := os.Stat(dir); err != nil {
			missing = append(missing, string(name))
			continue
		}
		view, err := deps.OpenRepository(dir, name)
		if err != nil {
			missing = append(missing, string(name))
			continue
		}
		desc, err := deps.ReadDescriptor(view)
		if err != nil {
			return err
		}
		views[name] = view
		knowledge := desc.Knowledge || slices.Contains(cfg.Knowledge, name)
		repo := mapwriter.Repository{Name: name, DefaultBranch: view.DefaultBranch(), SHA: view.SHA(), Knowledge: knowledge, Docs: ports.RootDocs(view)}
		if knowledge {
			repo.Glossary = deps.ReadGlossary(view)
		}
		repos = append(repos, repo)
		facts = append(facts, desc.Facts...)
		if cfg.RequirementPattern != nil {
			if prs, err := deps.PullRequests(name, view.DefaultBranch()); err == nil {
				for _, pr := range prs {
					commits[name] = append(commits[name], domain.Commit{SHA: pr.MergeSHA, Message: pr.Body, Files: pr.Files, PR: pr.Number})
				}
				viaPR++
			} else {
				fmt.Fprintf(stderr, "%s: pull request history unavailable (%v); using commit messages, so its Requirement history is partial\n", name, err)
				hist, ok := view.(ports.CommitHistory)
				if !ok {
					return fmt.Errorf("%s: %s cannot list commits", name, dir)
				}
				cs, err := hist.Commits()
				if err != nil {
					return err
				}
				commits[name] = cs
				viaCommit++
			}
		}
		for _, x := range xs {
			fx, err := x.Extract(view, facts)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", name, x.Name(), err)
			}
			facts = append(facts, fx...)
		}
	}
	// A partial Map would overwrite the last good one and drop profiles, so write nothing.
	if len(missing) > 0 {
		for _, m := range missing {
			fmt.Fprintf(stderr, "%s: no clone found under %s\n", m, root)
		}
		return fmt.Errorf("%d repositories not found; Map left unchanged", len(missing))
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
	var hist *mapwriter.History
	if cfg.RequirementPattern != nil {
		core.AttachRequirements(units, commits, cfg.RequirementPattern)
		hist = &mapwriter.History{Source: domain.CommitSource, Partial: viaCommit > 0}
		switch {
		case viaCommit == 0 && viaPR > 0:
			hist.Source = domain.PullRequestSource
		case viaPR > 0:
			hist.Source = domain.MixedSource
		}
	}
	return deps.WriteMap(wsDir, repos, units, hist)
}
