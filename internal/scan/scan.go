// Package scan is the scan use case: it reads a Workspace's Repositories and writes the Map.
package scan

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/retry"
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
	// JournalPath says where the Run journal of a scan of the Workspace in dir is kept, outside the
	// Map folder; nil means the scan keeps no Run journal.
	JournalPath func(dir string) (string, error)
	// Retry says how a Work item that fails with a Retryable failure is tried again; the zero value is
	// 3 attempts with backoff.
	Retry retry.Policy
}

// RepositorySummary is one Repository's scan outcome for a person reading the terminal summary.
type RepositorySummary struct {
	Name           domain.RepositoryName
	Units          int
	Components     int
	Warnings       []string
	ZeroUnitReason string
	// Retries counts the times this Repository's work was tried again after a Retryable failure in this run.
	Retries int
}

// Summary is the scan outcome rendered for people; structured logs remain the machine interface.
type Summary struct {
	Repositories        []RepositorySummary
	UnitsMissingProfile int
	// Retries is the sum of the Repositories' retries in this run.
	Retries int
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

// Options says what a scan does with an unfinished Run journal; the zero value refuses to run over one.
type Options struct {
	// Resume continues from the journal, reusing finished Repositories whose SHA and Workspace settings are unchanged.
	Resume bool
	// Fresh discards an unfinished journal and scans every Repository.
	Fresh bool
}

// ErrInterrupted is returned when a scan was stopped before it finished; its Run journal is kept for --resume.
var ErrInterrupted = errors.New("scan interrupted")

// RunWithSummary is Run plus the per-Repository outcome a terminal UI renders.
func RunWithSummary(root, wsDir string, log *slog.Logger, deps Deps) (summary Summary, err error) {
	return RunWithOptions(context.Background(), root, wsDir, log, deps, Options{})
}

// RunWithOptions is RunWithSummary that can be interrupted through ctx and can resume or discard a Run journal.
func RunWithOptions(ctx context.Context, root, wsDir string, log *slog.Logger, deps Deps, opts Options) (summary Summary, err error) {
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
	var failed []string
	in := RepositoryInput{Root: root, WorkspaceDir: wsDir, Config: cfg, Extractors: xs, Deps: deps, Log: log}
	journal, err := startJournal(wsDir, cfg, deps, opts)
	if err != nil {
		return Summary{}, err
	}
	defer func() {
		if ferr := journal.finish(); ferr != nil {
			err = errors.Join(err, ferr)
		}
	}()
	for _, name := range cfg.Repositories {
		if cerr := ctx.Err(); cerr != nil {
			return Summary{}, interrupted(journal, cerr)
		}
		res, reused := journal.saved(in, name)
		if reused {
			log.Info("reusing the saved result of a finished repository", "repository", name)
			// Retries made by the run that saved this result are not this run's.
			res.Summary.Retries = 0
		} else {
			if err := journal.begin(name); err != nil {
				return Summary{}, err
			}
			retries, scanErr := deps.Retry.Do(ctx, func() error {
				var err error
				res, err = ScanRepository(ctx, in, name)
				return err
			})
			res.Summary.Retries += retries
			attempts := retries + 1
			if cerr := ctx.Err(); cerr != nil && scanErr != nil {
				return Summary{}, interrupted(journal, cerr)
			}
			if scanErr != nil && retry.IsRetryable(scanErr) {
				// A Retryable failure that outlasted its attempts fails this Work item only; the other
				// Repositories are still scanned, so a --resume redoes just this one.
				if jerr := journal.record(name, RepositoryScan{}, attempts, scanErr); jerr != nil {
					return Summary{}, jerr
				}
				log.Warn("repository failed after its retries", "repository", name, "attempts", attempts, "error", scanErr)
				failed = append(failed, fmt.Sprintf("%s: failed after %d attempts: %v", name, attempts, scanErr))
				rows[rowOf[name]].Retries = retries
				rows[rowOf[name]].Warnings = append(rows[rowOf[name]].Warnings, fmt.Sprintf("failed after %d attempts: %v", attempts, scanErr))
				continue
			}
			if scanErr != nil {
				if jerr := journal.record(name, res, attempts, scanErr); jerr != nil {
					log.Warn("Run journal not updated", "repository", name, "error", jerr)
				}
				return Summary{}, scanErr
			}
			if err := journal.record(name, res, attempts, nil); err != nil {
				return Summary{}, err
			}
		}
		rows[rowOf[name]] = res.Summary
		if res.Problem != "" {
			problems = append(problems, res.Problem)
		}
		if res.Repository == nil {
			continue
		}
		views[name] = res.View
		repos = append(repos, *res.Repository)
		areas = append(areas, res.Areas...)
		facts = append(facts, res.Facts...)
		if len(res.Commits) > 0 {
			commits[name] = res.Commits
		}
		viaPR += res.ViaPR
		viaCommit += res.ViaCommit
		truncated += res.Truncated
	}
	// An interrupt during the last Repository must not write the Map either.
	if cerr := ctx.Err(); cerr != nil {
		return Summary{}, interrupted(journal, cerr)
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
	for _, r := range rows {
		summary.Retries += r.Retries
	}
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
		err = fmt.Errorf("%d repositories could not be opened; Map left unchanged: %s", len(problems), strings.Join(problems, "; "))
	}
	if len(failed) > 0 {
		for _, f := range failed {
			log.Warn("repository failed", "problem", f)
		}
		err = errors.Join(err, fmt.Errorf("%d repositories failed after their retries; Map left unchanged: %s", len(failed), strings.Join(failed, "; ")))
	}
	if err != nil {
		return summary, err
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
	if err := journal.remove(); err != nil {
		return summary, err
	}
	log.Info("scan completed", "repositories", len(repos), "units", len(units))
	return summary, nil
}

// interrupted keeps the Run journal (in-flight Work items back to pending) and builds the interrupted outcome.
func interrupted(journal *scanJournal, cause error) error {
	if jerr := journal.interrupt(); jerr != nil {
		return errors.Join(fmt.Errorf("%w: %w", ErrInterrupted, cause), jerr)
	}
	return fmt.Errorf("%w: run atlas scan --resume to continue: %w", ErrInterrupted, cause)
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
