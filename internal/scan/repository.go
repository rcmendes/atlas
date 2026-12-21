package scan

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/retry"
)

// RepositoryInput is what extracting one Repository needs: where it lives, the Workspace settings and the adapters.
type RepositoryInput struct {
	// Root is the folder holding the clones; WorkspaceDir is the Map folder, which may sit inside a clone.
	Root, WorkspaceDir string
	Config             core.Workspace
	Extractors         []ports.Extractor
	Deps               Deps
	Log                *slog.Logger
	// Dirs holds each Core Repository's clone, matched by origin remote; a Repository missing from it has no
	// clone. Nil means each Repository is looked for in the folder named after it.
	Dirs map[domain.RepositoryName]string
	// PullRequests holds each Repository's merged pull requests as the last scan that wrote the Map fetched them,
	// so this scan fetches only those updated since. Read only.
	PullRequests map[domain.RepositoryName]PullRequestHistory
}

// RepositoryScan is one Repository's facts, warnings and summary row, ready to be merged into the Map.
type RepositoryScan struct {
	// Repository is nil when the Repository could not be opened; Problem then says why.
	Repository *core.Repository
	// View is not saved in the Run journal: a resumed scan opens the Repository again.
	View ports.RepositoryView `json:"-"`
	// Facts holds the Descriptor's facts, then the Extractors' facts, of this Repository only.
	Facts []domain.UnitFact
	// Grants are the Topic grants this Repository's files state for Units that may sit in other Repositories.
	Grants  []domain.TopicGrant
	Areas   []domain.ProductArea
	Commits []domain.Commit
	Summary RepositorySummary
	Problem string
	// ViaPR, ViaCommit and Truncated count how Requirement history was read for this Repository.
	ViaPR, ViaCommit, Truncated int
	// PullRequests is every merged pull request this scan fetched, nil when it fetched none. Not saved in the Run
	// journal: a resumed result keeps the history the scan cache already holds.
	PullRequests *PullRequestHistory `json:"-"`
}

// locate returns where a Repository is cloned, the paths to leave out of it (the Workspace's exclusions
// plus the Map folder when it lives inside the clone), and that Map folder's path in the clone.
func locate(in RepositoryInput, name domain.RepositoryName) (dir string, exclude []string, mapFolder string) {
	dir = filepath.Join(in.Root, name.Folder())
	if in.Dirs != nil {
		// "" for a Repository with no matching clone: the callers' os.Stat then fails, as for a missing folder.
		dir = in.Dirs[name]
	}
	exclude = in.Config.Exclude
	mapFolder, _ = mapFolderIn(dir, in.WorkspaceDir)
	if mapFolder != "" {
		exclude = append(slices.Clone(in.Config.Exclude), mapFolder)
	}
	return dir, exclude, mapFolder
}

// openView opens a cloned Repository; ok is false when it has no clone or cannot be opened.
func openView(in RepositoryInput, name domain.RepositoryName) (view ports.RepositoryView, ok bool) {
	dir, ex, _ := locate(in, name)
	if _, err := os.Stat(dir); err != nil {
		return nil, false
	}
	view, err := in.Deps.OpenRepository(dir, name, ex)
	return view, err == nil
}

// closeView releases what a view holds open while it is read, such as gitrepo's cat-file process; a view
// with no Close holds nothing.
func closeView(v ports.RepositoryView) error {
	if c, ok := v.(io.Closer); ok {
		return c.Close()
	}
	return nil
}

// reopen opens a Repository again for a result saved by an earlier run and keeps the result only while the
// Repository is still at the SHA it was scanned at, so the merge has its view as after a scan. The default
// branch and web link are read again: they come from the clone's refs and config, not from that commit.
func reopen(in RepositoryInput, name domain.RepositoryName, res RepositoryScan) (RepositoryScan, bool) {
	if res.Repository == nil {
		return RepositoryScan{}, false
	}
	view, ok := openView(in, name)
	if !ok {
		return RepositoryScan{}, false
	}
	// No file is read here, so this only guards against a view that holds something open; a failed Close
	// does not make the saved result wrong.
	if err := closeView(view); err != nil {
		in.Log.Warn("repository view not closed after checking its saved result", "repository", name, "error", err)
	}
	if view.SHA() != res.Repository.SHA {
		return RepositoryScan{}, false
	}
	repo := *res.Repository
	repo.DefaultBranch, repo.WebBase = view.DefaultBranch(), ""
	if rm, ok := view.(ports.Remoter); ok {
		repo.WebBase = core.WebBase(rm.Remote())
	}
	res.Repository, res.View = &repo, view
	return res, true
}

// ScanRepository extracts the facts of one Repository. It never reads another Repository's facts:
// each Extractor receives only the facts of this Repository. A Retryable failure is returned as an
// error for the caller to try again; a missing clone or a Repository that cannot be opened is a
// permanent failure, reported in Problem. A rate-limited pull request history call is retried here,
// and falls back to commit messages when it still fails.
func ScanRepository(ctx context.Context, in RepositoryInput, name domain.RepositoryName) (_ RepositoryScan, err error) {
	cfg, deps, log := in.Config, in.Deps, in.Log
	res := RepositoryScan{Summary: RepositorySummary{Name: name}}
	dir, ex, mapFolder := locate(in, name)
	if _, err := os.Stat(dir); err != nil {
		res.Problem = fmt.Sprintf("%s: no clone found under %s", name, in.Root)
		res.Summary.ZeroUnitReason = "not cloned"
		return res, nil
	}
	view, err := deps.OpenRepository(dir, name, ex)
	if err != nil {
		err = retry.TransientIO(err)
		if retry.IsRetryable(err) {
			return RepositoryScan{}, fmt.Errorf("%s: %w", name, err)
		}
		res.Problem = err.Error()
		res.Summary.Warnings = append(res.Summary.Warnings, err.Error())
		return res, nil
	}
	// Extraction is the only reading; the view stays open for TreeHash and Files after Close. A failed Close
	// never fails a finished scan; on a failed scan it joins the error, where the scan's own error still
	// decides whether to retry.
	defer func() {
		cerr := closeView(view)
		switch {
		case cerr == nil:
		case err == nil:
			log.Warn("repository view not closed", "repository", name, "error", cerr)
		default:
			err = errors.Join(err, fmt.Errorf("%s: close view: %w", name, cerr))
		}
	}()
	desc, err := deps.ReadDescriptor(view)
	if err != nil {
		return RepositoryScan{}, fmt.Errorf("%s: %w", name, err)
	}
	res.View = view
	knowledge := desc.Knowledge || slices.Contains(cfg.Knowledge, name)
	repo := core.Repository{Name: name, DefaultBranch: view.DefaultBranch(), SHA: view.SHA(), Knowledge: knowledge, Docs: ports.RootDocs(view), DocHashes: ports.RootDocHashes(view), Skipped: skippedGroups(view.Files(), ex, mapFolder)}
	if rm, ok := view.(ports.Remoter); ok {
		repo.WebBase = core.WebBase(rm.Remote())
	}
	if knowledge {
		repo.Glossary = deps.ReadGlossary(view)
		res.Areas = deps.ReadProductAreas(view)
	}
	res.Repository = &repo
	res.Facts = append(res.Facts, desc.Facts...)
	if cfg.RequirementPattern != nil {
		if err := readHistory(ctx, in, name, view, dir, ex, &res); err != nil {
			return RepositoryScan{}, err
		}
	}
	filtered := ports.Filtered(view, ex)
	for _, x := range in.Extractors {
		fx, err := x.Extract(filtered, res.Facts)
		var warns ports.Warnings
		var partial ports.Partial
		if errors.As(err, &partial) {
			for _, w := range partial.Warnings {
				log.Warn("repository read partially", "repository", name, "extractor", x.Name(), "problem", w)
			}
			res.Summary.Warnings = append(res.Summary.Warnings, partial.Warnings...)
			res.Summary.Partial = true
			res.Repository.Partial = true
			err = nil
		}
		if errors.As(err, &warns) {
			for _, w := range warns {
				log.Warn("contract skipped", "repository", name, "extractor", x.Name(), "problem", w)
			}
			res.Summary.Warnings = append(res.Summary.Warnings, warns...)
			err = nil
		}
		if err != nil {
			return RepositoryScan{}, fmt.Errorf("%s: %s: %w", name, x.Name(), err)
		}
		res.Facts = append(res.Facts, fx...)
		gx, ok := x.(ports.GrantExtractor)
		if !ok {
			continue
		}
		grants, err := gx.ExtractGrants(filtered)
		if errors.As(err, &warns) {
			for _, w := range warns {
				log.Warn("topic ACL entry skipped", "repository", name, "extractor", x.Name(), "problem", w)
			}
			res.Summary.Warnings = append(res.Summary.Warnings, warns...)
			err = nil
		}
		if err != nil {
			return RepositoryScan{}, fmt.Errorf("%s: %s: %w", name, x.Name(), err)
		}
		res.Grants = append(res.Grants, grants...)
	}
	res.Summary.MessageTypes, res.Summary.UnresolvedMessageUses = countMessageUses(res.Facts)
	return res, nil
}

// readHistory adds a Repository's Requirement history to res. Pull request titles and bodies are read when
// GitHub access works; default-branch commit messages are always read too, so IDs cited only by direct pushes
// are not lost. Neither is fixed by the scanned SHA: pull requests come from GitHub, and commits are listed up
// to the branch head, past commits that touched only skipped files. So a reused result reads it again.
func readHistory(ctx context.Context, in RepositoryInput, name domain.RepositoryName, view ports.RepositoryView, dir string, ex []string, res *RepositoryScan) error {
	deps, log := in.Deps, in.Log
	base := view.DefaultBranch()
	prior := in.PullRequests[name]
	if prior.Base != base {
		prior = PullRequestHistory{Base: base}
	}
	var prs []ports.PullRequest
	prRetries, prErr := deps.Retry.Do(ctx, func() error {
		delta, mark, err := deps.PullRequests(name, base, prior.Watermark)
		if err == nil {
			prs = mergePullRequests(prior.PullRequests, delta)
			res.PullRequests = &PullRequestHistory{Base: base, Watermark: mark, PullRequests: prs}
		}
		return retry.TransientIO(err)
	})
	res.Summary.Retries += prRetries
	if cerr := ctx.Err(); cerr != nil && prErr != nil {
		return cerr
	}
	if prErr == nil {
		for _, pr := range prs {
			if pr.FilesTruncated {
				res.Truncated++
			}
			res.Commits = append(res.Commits, mappedCommits([]domain.Commit{{SHA: pr.MergeSHA, Message: pr.Title + "\n" + pr.Body, Files: pr.Files, PR: pr.Number, PRTitle: pr.Title}}, ex)...)
		}
		res.ViaPR++
	} else {
		log.Warn("pull request history unavailable; using commit messages, so its Requirement history is partial", "repository", name, "retries", prRetries, "error", prErr)
		res.Summary.Warnings = append(res.Summary.Warnings, "pull request history unavailable; using commit messages")
		res.ViaCommit++
	}
	history, ok := view.(ports.CommitHistory)
	if !ok {
		return fmt.Errorf("%s: %s cannot list commits", name, dir)
	}
	cs, err := history.Commits()
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	res.Commits = append(res.Commits, mappedCommits(cs, ex)...)
	return nil
}

// countMessageUses counts the distinct Message types and the distinct unresolved listener and publish-site payloads the facts name,
// per Unit, so a type consumed in several files of one Unit counts once.
func countMessageUses(facts []domain.UnitFact) (messageTypes, unresolved int) {
	type key struct {
		unit domain.UnitKey
		kind domain.UseKind
		name string
	}
	seen := map[key]bool{}
	for _, f := range facts {
		for _, u := range f.Uses {
			if u.Kind != domain.MessageUse && u.Kind != domain.UnresolvedPayloadUse {
				continue
			}
			k := key{f.UnitKey, u.Kind, u.Name}
			if seen[k] {
				continue
			}
			seen[k] = true
			if u.Kind == domain.MessageUse {
				messageTypes++
			} else {
				unresolved++
			}
		}
	}
	return messageTypes, unresolved
}

// mergePullRequests lays the pull requests updated since the last fetch over the ones it stored, matched by number,
// and orders them by number, as a full fetch of the oldest first would list them.
func mergePullRequests(stored, updated []ports.PullRequest) []ports.PullRequest {
	byNumber := make(map[int]ports.PullRequest, len(stored)+len(updated))
	for _, pr := range stored {
		byNumber[pr.Number] = pr
	}
	for _, pr := range updated {
		byNumber[pr.Number] = pr
	}
	out := make([]ports.PullRequest, 0, len(byNumber))
	for _, pr := range byNumber {
		out = append(out, pr)
	}
	slices.SortFunc(out, func(a, b ports.PullRequest) int { return a.Number - b.Number })
	return out
}
