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
	LoadWorkspace func(dir string) (core.Workspace, error)
	// Clones lists the git clones directly under the scan root with their origin remotes. Core Repositories are
	// matched to clones by origin, and every other clone is a Stray. Nil means each Core Repository is looked
	// for in the folder named after it, and no Strays are reported.
	Clones           func(root string) ([]Clone, error)
	OpenRepository   func(dir string, name domain.RepositoryName, exclude []string) (ports.RepositoryView, error)
	ReadDescriptor   func(ports.RepositoryView) (ports.Descriptor, error)
	ReadGlossary     func(ports.RepositoryView) []domain.GlossaryTerm
	ReadProductAreas func(ports.RepositoryView) []domain.ProductArea
	// PullRequests lists merged pull requests updated at or after since ("" for all), with the watermark to pass as
	// since next time; it errors when GitHub access is unavailable.
	PullRequests func(repo domain.RepositoryName, base, since string) (prs []ports.PullRequest, watermark string, err error)
	// Extractors returns the Ecosystem Extractors plus the Workspace's Convention rules, sorted by stage.
	Extractors   func(rules []domain.ConventionRule) []ports.Extractor
	ReadPrevious func(dir string) []core.MapUnit
	WriteMap     func(dir string, repos []core.Repository, units []core.MapUnit, hist *core.History) error
	// WriteScanTime records scan freshness for a local-only Map; nil means freshness is not recorded.
	WriteScanTime func(dir, root string) error
	// JournalPath says where the Run journal of a scan of the Workspace in dir is kept, outside the
	// Map folder; nil means the scan keeps no Run journal.
	JournalPath func(dir string) (string, error)
	// Version is the Atlas version running the scan. A release version keeps the scan cache beside the Run
	// journal and reuses it; "" or "dev" never reads or writes it, as an unreleased build's facts may differ.
	Version string
	// EnrichmentActive says who keeps an Enrichment run of the Workspace in dir active (a running process or
	// an agent's unexpired Lease), or "" when none does; a scan is refused while one is. Nil means no check.
	EnrichmentActive func(dir string) (string, error)
	// WithJournalLock runs fn holding the lock every Enrichment claim takes, so the activity check and the
	// scan's own journal save are one step no claim or run can land inside. Nil means no lock.
	WithJournalLock func(dir string, fn func() error) error
	// WithMapLock runs fn holding the lock every Enrichment apply takes around its Map write; the scan writes
	// the Map inside it, so the two never interleave. Nil means no lock.
	WithMapLock func(dir string, fn func() error) error
	// Retry says how a Work item that fails with a Retryable failure is tried again; the zero value is
	// 3 attempts with backoff.
	Retry retry.Policy
	// Progress receives one Event per Work item step of a scan, for a live display; nil means none. Workers
	// call it from several goroutines at once, so it must be safe for concurrent use.
	Progress func(Event)
}

// EventKind says what happened to a Work item.
type EventKind int

const (
	// Queued is sent once, when the run's Work items are queued; Event.Total is how many.
	Queued EventKind = iota
	// Started is a worker taking a Work item.
	Started
	// Retried is a worker trying a Work item again after a Retryable failure; Event.Attempt is the new attempt
	// number in this run (2 for the first retry) and Event.Reason the failure that caused it.
	Retried
	// Reused is a Work item whose finished result from an earlier run was kept.
	Reused
	// Finished is a Work item that succeeded.
	Finished
	// Failed is a Work item recorded as failed in the Run journal; Event.Attempt is how many times it was
	// tried in this run and Event.Reason says why.
	Failed
)

// Event is one step of a Work item, or the queueing of all of them, as seen by Deps.Progress.
type Event struct {
	Kind       EventKind
	Repository domain.RepositoryName
	Total      int
	Attempt    int
	Reason     string
	// Prior is how many attempts the Run journal already held for the Work item from earlier runs of a resumed
	// scan; it is sent on Started, Reused, Retried and Failed so a display can match the journal's totals.
	Prior int
}

// emit sends e to the progress callback, if there is one.
func (d Deps) emit(e Event) {
	if d.Progress != nil {
		d.Progress(e)
	}
}

// Clone is a git clone directly under the scan root: its folder name and its origin remote, "" when it has none.
type Clone struct {
	Folder, Origin string
}

// Stray is a clone in the scan root that the scan skipped: no Workspace profile lists its origin, the origin
// falls under an exclusion, or it is a second clone of a Core Repository already mapped from another folder.
type Stray struct {
	// Origin is the clone's origin as host and path, without scheme or credentials; "" when it has none.
	Folder, Origin string
	// Excluded is the exclusion the origin falls under; nil when the clone is merely unlisted.
	Excluded *core.Exclusion
	// DuplicateOf is the Core Repository this clone is a second copy of; "" when it is not one.
	DuplicateOf domain.RepositoryName
}

// Status is "duplicate", "excluded" or "unlisted".
func (s Stray) Status() string {
	switch {
	case s.DuplicateOf != "":
		return "duplicate"
	case s.Excluded != nil:
		return "excluded"
	}
	return "unlisted"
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
	// MessageTypes and UnresolvedMessageUses count the Message types this Repository's Units consume or publish and the
	// listener or publish-site payload types its source named but its files' imports did not resolve.
	MessageTypes, UnresolvedMessageUses int
	// Partial says an Extractor stopped before reading the whole Repository; its warnings say why.
	Partial bool
}

// Summary is the scan outcome rendered for people; structured logs remain the machine interface.
type Summary struct {
	Repositories        []RepositorySummary
	UnitsMissingProfile int
	// Retries is the sum of the Repositories' retries in this run.
	Retries int
	// PublishesConsumes counts the directed Publishes / Consumes entries of all Units by what they joined on.
	PublishesConsumes map[domain.JoinKey]int
	// ConfigConfirmed and ConfigMismatches count the Publishes / Consumes entries found in source that a Topic ACL
	// confirms, and those it does not list.
	ConfigConfirmed, ConfigMismatches int
	// EntryPoints counts contract Entry points by Interface kind, and command Entry points under "command".
	EntryPoints map[domain.InterfaceKind]int
	// Enrichment is workspace.yaml's enrichment block, so the next step names the right mode.
	Enrichment core.Enrichment
	// Strays are the clones in the scan root that were skipped, in folder order.
	Strays []Stray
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
	// Jobs is how many Repositories are scanned at once; 0 means DefaultJobs for this machine.
	Jobs int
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
	dirs, strays, err := matchClones(root, wsDir, cfg, deps)
	if err != nil {
		return Summary{}, err
	}
	summary.Strays = strays
	for _, s := range strays {
		attrs := []any{"folder", s.Folder, "status", s.Status()}
		if s.Excluded != nil {
			attrs = append(attrs, "exclusion", s.Excluded.String())
		}
		log.Info("clone skipped", append(attrs, "origin", s.Origin)...)
	}
	var facts []domain.UnitFact
	var grants []domain.TopicGrant
	var areas []domain.ProductArea
	var repos []core.Repository
	var problems []string
	commits := map[domain.RepositoryName][]domain.Commit{}
	views := map[domain.RepositoryName]ports.RepositoryView{}
	viaPR, viaCommit, truncated := 0, 0, 0
	xs, err := withExtractorSettings(deps.Extractors(cfg.Conventions), cfg.ExtractorSettings)
	if err != nil {
		return Summary{}, err
	}
	rows := make([]RepositorySummary, len(cfg.Repositories))
	rowOf := map[domain.RepositoryName]int{}
	for i, name := range cfg.Repositories {
		rows[i].Name = name
		rowOf[name] = i
	}
	var failed []string
	in := RepositoryInput{Root: root, WorkspaceDir: wsDir, Config: cfg, Extractors: xs, Deps: deps, Log: log, Dirs: dirs}
	journal, err := startJournal(wsDir, cfg, deps, opts)
	if err != nil {
		return Summary{}, err
	}
	defer func() {
		if ferr := journal.finish(); ferr != nil {
			err = errors.Join(err, ferr)
		}
	}()
	jobs, err := poolSize(opts.Jobs)
	if err != nil {
		return Summary{}, err
	}
	basis, err := settingsBasis(cfg)
	if err != nil {
		return Summary{}, err
	}
	cache := loadCache(wsDir, basis, deps, opts, log)
	in.PullRequests = cache.pullRequests()
	deps.emit(Event{Kind: Queued, Total: len(cfg.Repositories)})
	outs := scanRepositories(ctx, in, journal, cache, jobs)
	reused, scanned := 0, 0
	// Merge in workspace.yaml order, whatever order the Repositories finished in, so the Map is
	// byte-identical to a serial scan.
	for i, name := range cfg.Repositories {
		o := outs[i]
		switch {
		case o.err != nil:
			return Summary{}, o.err
		case !o.done:
			if cerr := ctx.Err(); cerr != nil {
				return Summary{}, interrupted(journal, cerr)
			}
			continue
		}
		res := o.res
		if o.reused {
			log.Info("reusing the saved result of a finished repository", "repository", name)
			reused++
		} else {
			scanned++
		}
		if o.failure != "" {
			failed = append(failed, o.failure)
			rows[rowOf[name]].Retries = o.retries
			rows[rowOf[name]].Warnings = append(rows[rowOf[name]].Warnings, o.warning)
			continue
		}
		rows[rowOf[name]] = res.Summary
		if res.Problem != "" {
			problems = append(problems, res.Problem)
		}
		if res.Repository == nil {
			continue
		}
		views[name] = res.View
		repo := *res.Repository
		// Set here, not in the journal, so a reused result still gets this scan's membership.
		repo.Profiles = cfg.ProfilesOf(name)
		repos = append(repos, repo)
		areas = append(areas, res.Areas...)
		facts = append(facts, res.Facts...)
		grants = append(grants, res.Grants...)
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
	units := core.MergeFacts(facts, cfg.Classifier())
	unmatched, ambiguous := core.LinkTopicGrants(units, grants)
	core.LinkMessageTypes(units)
	if len(unmatched) > 0 {
		log.Info("topic ACL files name no Service of this Workspace", "names", strings.Join(unmatched, ","))
	}
	if len(ambiguous) > 0 {
		log.Warn("topic ACL names match several Services; none was linked", "names", strings.Join(ambiguous, ","))
	}
	aclWarnings := aclGrantWarnings(grants, unmatched, ambiguous)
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
	summary.PublishesConsumes = map[domain.JoinKey]int{}
	unlinked := map[domain.RepositoryName]bool{}
	for _, u := range units {
		for _, r := range u.PublishesConsumes {
			if r.JoinKey != "" {
				summary.PublishesConsumes[r.JoinKey]++
			}
			switch r.Configuration {
			case domain.ConfigConfirmed:
				summary.ConfigConfirmed++
			case domain.ConfigMismatch:
				summary.ConfigMismatches++
			}
		}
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
	for _, w := range aclWarnings {
		if i, ok := rowOf[w.repository]; ok {
			rows[i].Warnings = append(rows[i].Warnings, w.text)
		}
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
		err = errors.Join(err, fmt.Errorf("%d repositories failed; Map left unchanged: %s", len(failed), strings.Join(failed, "; ")))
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
	write := func() error { return deps.WriteMap(wsDir, repos, units, hist) }
	if deps.WithMapLock != nil {
		err = deps.WithMapLock(wsDir, write)
	} else {
		err = write()
	}
	if err != nil {
		return summary, err
	}
	if deps.WriteScanTime != nil {
		if err := deps.WriteScanTime(wsDir, root); err != nil {
			return summary, err
		}
	}
	saveCache(wsDir, basis, in, outs, log)
	if err := journal.remove(); err != nil {
		return summary, err
	}
	log.Info("scan completed", "repositories", len(repos), "units", len(units), "reused", reused, "scanned", scanned)
	return summary, nil
}

// matchClones finds each Core Repository's clone under root by its origin remote, and lists every other clone
// as a Stray. A clone holding the Map folder wsDir is neither: it is the Map's own repository. With no
// Deps.Clones it returns nil maps, so Repositories are located by folder name.
func matchClones(root, wsDir string, cfg core.Workspace, deps Deps) (map[domain.RepositoryName]string, []Stray, error) {
	if deps.Clones == nil {
		return nil, nil, nil
	}
	clones, err := deps.Clones(root)
	if err != nil {
		return nil, nil, fmt.Errorf("list the clones under %s: %w", root, err)
	}
	coreByRemote := map[string]domain.RepositoryName{}
	for i, u := range cfg.RemoteURLs {
		if i < len(cfg.Repositories) {
			coreByRemote[domain.RemoteIdentity(u)] = cfg.Repositories[i]
		}
	}
	dirs := map[domain.RepositoryName]string{}
	var strays []Stray
	for _, c := range clones {
		dir := filepath.Join(root, c.Folder)
		name, listed := coreByRemote[domain.RemoteIdentity(c.Origin)]
		listed = listed && c.Origin != ""
		_, taken := dirs[name]
		if listed && !taken {
			dirs[name] = dir
			continue
		}
		if _, inside := mapFolderIn(dir, wsDir); inside || sameDir(dir, wsDir) {
			continue
		}
		// The identity drops any credentials an origin URL carries, as the Stray is logged and printed.
		s := Stray{Folder: c.Folder, Origin: domain.RemoteIdentity(c.Origin)}
		if listed {
			// The first folder in folder order is mapped; later clones of the same origin are skipped.
			s.DuplicateOf = name
		} else if e, ok := cfg.Exclusion(c.Origin); ok {
			s.Excluded = &e
		}
		strays = append(strays, s)
	}
	return dirs, strays, nil
}

// sameDir reports whether a and b are the same folder once symlinks are resolved.
func sameDir(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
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

type repoWarning struct {
	repository domain.RepositoryName
	text       string
}

// aclGrantWarnings reports, for the Repository holding each Topic ACL file, the Unit names that matched no Service
// and those that matched several. Only the Unit name appears: never a Topic, a path or any file content.
func aclGrantWarnings(grants []domain.TopicGrant, unmatched, ambiguous []string) []repoWarning {
	kinds := map[string]string{}
	for _, n := range unmatched {
		kinds[n] = "topic ACL names no Service: "
	}
	for _, n := range ambiguous {
		kinds[n] = "topic ACL names several Services, none linked: "
	}
	seen := map[repoWarning]bool{}
	var out []repoWarning
	for _, g := range grants {
		prefix, ok := kinds[g.Unit]
		if !ok {
			continue
		}
		w := repoWarning{g.Source.Repository, prefix + g.Unit}
		if !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].repository != out[j].repository {
			return out[i].repository < out[j].repository
		}
		return out[i].text < out[j].text
	})
	return out
}
