package scan

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// scanCache holds each Repository's result from the last scan that wrote the Map. It lives beside the Run
// journal, on this machine and outside the Map folder, so a later scan reuses a Repository whose scanned SHA,
// Map folder position, Workspace settings and Atlas version are unchanged. A nil cache reuses nothing.
//
// Inputs to a RepositoryScan that the scanned SHA, settings and version do not fix, and how reuse handles each:
//   - Map folder position inside the clone (changes the exclude list, Skipped and the SHA): keyed per entry.
//   - Pull requests from GitHub and commits up to the branch head (past commits touching only skipped files),
//     with ViaPR, ViaCommit, Truncated and their warning: read again on every reuse (readHistory). Commits are not
//     stored; pull requests are, in PullRequests, so the read fetches only those GitHub updated since.
//   - Default branch and WebBase, from the clone's refs and origin in git config: read again (reopen).
//   - Profiles, TreeHash, zero-Unit reasons, link and ACL warnings, aliases and carried profiles: computed at merge.
//   - Retries: reset on reuse.
//   - Extractor time budgets (wall clock): end in Partial, which is never cached.
//   - Environment variables: none are read by a scan.
type scanCache struct {
	Version      string                               `json:"version"`
	Basis        string                               `json:"basis"`
	Repositories map[domain.RepositoryName]cachedScan `json:"repositories"`
	// PullRequests is kept whatever the scanned SHA: a Repository with new commits is the one with new pull requests.
	PullRequests map[domain.RepositoryName]PullRequestHistory `json:"pullRequests,omitempty"`
}

// PullRequestHistory is every pull request merged into Base as of Watermark, the GitHub update time of the
// newest-updated one when they were fetched: a pull request merged or edited later has a later update time.
type PullRequestHistory struct {
	Base         string              `json:"base"`
	Watermark    string              `json:"watermark,omitempty"`
	PullRequests []ports.PullRequest `json:"pullRequests"`
}

// pullRequests returns the stored pull request histories; none for a nil cache.
func (c *scanCache) pullRequests() map[domain.RepositoryName]PullRequestHistory {
	if c == nil {
		return nil
	}
	return c.PullRequests
}

type cachedScan struct {
	// MapFolder is the Map folder's path inside the clone, "" when it is outside: it changes what is left out.
	MapFolder string         `json:"mapFolder,omitempty"`
	Result    RepositoryScan `json:"result"`
}

// cachePath is where the scan cache of the Workspace in wsDir is kept; ok is false when the scan keeps none:
// no Run journal, or a build with no release version.
func cachePath(wsDir string, deps Deps) (path string, ok bool) {
	if deps.JournalPath == nil || deps.Version == "" || deps.Version == "dev" {
		return "", false
	}
	journal, err := deps.JournalPath(wsDir)
	if err != nil {
		return "", false
	}
	return filepath.Join(filepath.Dir(journal), "scan-cache.json"), true
}

// loadCache reads the scan cache this scan may reuse. --fresh deletes it, so a --resume of an interrupted --fresh
// scan cannot reuse it either. A cache of other settings or another version reuses nothing; one that cannot be
// read means a full scan with a warning, never an error.
func loadCache(wsDir, basis string, deps Deps, opts Options, log *slog.Logger) *scanCache {
	path, ok := cachePath(wsDir, deps)
	if !ok {
		return nil
	}
	if opts.Fresh {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Warn("scan cache not removed", "path", path, "error", err)
		}
		return nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	var c scanCache
	if err == nil {
		err = json.Unmarshal(raw, &c)
	}
	if err != nil {
		log.Warn("scan cache unreadable; scanning every repository", "path", path, "error", err)
		return nil
	}
	if c.Version != deps.Version || c.Basis != basis {
		return nil
	}
	return &c
}

// reuse returns a Repository's cached result when it still applies (see reopen), with its Requirement history
// read again, since that is not fixed by the scanned SHA.
func (c *scanCache) reuse(ctx context.Context, in RepositoryInput, name domain.RepositoryName) (RepositoryScan, bool) {
	if c == nil {
		return RepositoryScan{}, false
	}
	e, ok := c.Repositories[name]
	dir, ex, mapFolder := locate(in, name)
	if !ok || e.MapFolder != mapFolder {
		return RepositoryScan{}, false
	}
	res, ok := reopen(in, name, e.Result)
	if !ok {
		return RepositoryScan{}, false
	}
	res.Summary.Retries = 0
	if in.Config.RequirementPattern != nil {
		var h RepositoryScan
		if err := readHistory(ctx, in, name, res.View, dir, ex, &h); err != nil {
			return RepositoryScan{}, false
		}
		res.Commits, res.ViaPR, res.ViaCommit, res.Truncated, res.PullRequests = h.Commits, h.ViaPR, h.ViaCommit, h.Truncated, h.PullRequests
		res.Summary.Warnings = append(h.Summary.Warnings, res.Summary.Warnings...)
		res.Summary.Retries = h.Summary.Retries
	}
	return res, true
}

// saveCache replaces the scan cache with this scan's results, once the Map is written. A Repository no longer in
// the Workspace drops out, and a partial read is left out so the next scan reads it again. Degraded Requirement
// history is kept, since reuse reads the history again anyway. A result reused
// from the Run journal is left out too: the journal does not record which Atlas version produced it. A failed write
// only costs the next scan its reuse, so it is a warning. A Repository's pull requests are replaced only by a fetch
// that succeeded; otherwise the stored ones are kept, whatever happened to its result.
func saveCache(wsDir, basis string, in RepositoryInput, outs []outcome, log *slog.Logger) {
	path, ok := cachePath(wsDir, in.Deps)
	if !ok {
		return
	}
	c := scanCache{Version: in.Deps.Version, Basis: basis, Repositories: map[domain.RepositoryName]cachedScan{}, PullRequests: map[domain.RepositoryName]PullRequestHistory{}}
	for i, name := range in.Config.Repositories {
		res := outs[i].res
		if h := res.PullRequests; outs[i].done && h != nil {
			c.PullRequests[name] = *h
		} else if h, ok := in.PullRequests[name]; ok {
			c.PullRequests[name] = h
		}
		if !outs[i].done || outs[i].fromJournal || outs[i].failure != "" || res.Repository == nil || res.Repository.Partial || res.Summary.Partial {
			continue
		}
		// Commits are read again on every reuse (see reuse), so keeping them would only grow the file.
		res.Commits = nil
		_, _, mapFolder := locate(in, name)
		c.Repositories[name] = cachedScan{MapFolder: mapFolder, Result: res}
	}
	raw, err := json.Marshal(c)
	if err == nil {
		err = runjournal.WriteFile(path, raw)
	}
	if err != nil {
		log.Warn("scan cache not saved; the next scan reads every repository", "path", path, "error", err)
	}
}
