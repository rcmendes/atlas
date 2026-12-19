package scan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// scanJournal is the Run journal of one scan; the zero value (a nil pointer) keeps nothing.
type scanJournal struct {
	// mu serialises the workers that read and save the journal.
	mu      sync.Mutex
	j       *runjournal.Journal
	removed bool
}

// afterLeaseCheck is a test seam: startJournal calls it between the agent Lease check and the journal save,
// the window a competing claim must not be able to use.
var afterLeaseCheck = func() {}

// startJournal opens the Run journal of a scan and queues every Repository of the Workspace as a Work item.
// An unfinished journal is refused unless opts says to resume or discard it. A resumed journal keeps the
// results of finished Work items only when the Workspace settings are unchanged; failed and in-flight
// items go back to pending either way.
//
// Lock order: the Enrichment activity check and the journal save run under the enrich-journal lock (deps.WithJournalLock),
// the lock Enrichment's claim also takes, so a claim and a starting scan cannot both proceed: whichever
// takes the lock second sees the other's journal. The scan takes no other lock inside it.
func startJournal(wsDir string, cfg core.Workspace, deps Deps, opts Options) (*scanJournal, error) {
	if opts.Resume && opts.Fresh {
		return nil, errors.New("--resume and --fresh cannot be used together: --resume continues the unfinished scan, --fresh discards it")
	}
	if deps.WithJournalLock == nil {
		return startJournalLocked(wsDir, cfg, deps, opts)
	}
	var sj *scanJournal
	err := deps.WithJournalLock(wsDir, func() (err error) {
		sj, err = startJournalLocked(wsDir, cfg, deps, opts)
		return err
	})
	if err != nil {
		return nil, err
	}
	return sj, nil
}

func startJournalLocked(wsDir string, cfg core.Workspace, deps Deps, opts Options) (*scanJournal, error) {
	if deps.EnrichmentActive != nil {
		holder, err := deps.EnrichmentActive(wsDir)
		if err != nil {
			return nil, fmt.Errorf("check for a running Enrichment: %w", err)
		}
		if holder != "" {
			return nil, fmt.Errorf("an Enrichment run of this Workspace is active (%s): wait for it to finish, or for its leases to expire, before scanning", holder)
		}
	}
	afterLeaseCheck()
	if deps.JournalPath == nil {
		return &scanJournal{}, nil
	}
	path, err := deps.JournalPath(wsDir)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("fingerprint the Workspace settings: %w", err)
	}
	sum := sha256.Sum256(raw)
	basis := hex.EncodeToString(sum[:])
	names := make([]string, len(cfg.Repositories))
	for i, r := range cfg.Repositories {
		names[i] = string(r)
	}
	j := runjournal.New(path, "scan", wsDir, names)
	j.Basis = basis
	old, readErr := runjournal.Read(path)
	if readErr == nil && old.Active() {
		return nil, fmt.Errorf("another scan of this Workspace is running (%s, %s): wait for it to finish", old.Holder(), old.Summary())
	}
	if opts.Fresh {
		if err := j.Remove(); err != nil {
			return nil, fmt.Errorf("discard the Run journal: %w", err)
		}
	} else {
		switch {
		case errors.Is(readErr, os.ErrNotExist):
		case readErr != nil:
			return nil, fmt.Errorf("%w; run atlas scan --fresh to discard it", readErr)
		case !opts.Resume:
			return nil, fmt.Errorf("an unfinished Run journal exists for this Workspace (%s): run atlas scan --resume to continue it or atlas scan --fresh to discard it", old.Summary())
		case old.Basis == basis && slices.Equal(itemNames(old), names):
			old.ReturnInFlightToPending()
			old.RetryFailed()
			j = old
		}
	}
	j.Claim()
	if err := j.Save(); err != nil {
		return nil, fmt.Errorf("save Run journal: %w", err)
	}
	return &scanJournal{j: j}, nil
}

func itemNames(j *runjournal.Journal) []string {
	names := make([]string, len(j.Items))
	for i, it := range j.Items {
		names[i] = it.Name
	}
	return names
}

// saved returns the result a finished Work item kept, when it still applies: the Repository is still at the
// SHA it was scanned at. The Repository is opened again so the merge has its view, as after a scan.
func (s *scanJournal) saved(in RepositoryInput, name domain.RepositoryName) (RepositoryScan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil {
		return RepositoryScan{}, false
	}
	for _, it := range s.j.Items {
		if it.Name != string(name) || it.Status != runjournal.Done || len(it.Result) == 0 {
			continue
		}
		var res RepositoryScan
		if err := json.Unmarshal(it.Result, &res); err != nil || res.Repository == nil {
			return RepositoryScan{}, false
		}
		view, ok := openView(in, name)
		if !ok {
			return RepositoryScan{}, false
		}
		// Nothing is read here, so this only guards against a view that holds something open; a failed
		// Close does not make the saved result wrong.
		if err := closeView(view); err != nil {
			in.Log.Warn("repository view not closed after checking its saved result", "repository", name, "error", err)
		}
		if view.SHA() != res.Repository.SHA {
			return RepositoryScan{}, false
		}
		res.View = view
		return res, true
	}
	return RepositoryScan{}, false
}

// attempts is how many tries the Run journal holds for a Work item from earlier runs; 0 when it keeps none.
func (s *scanJournal) attempts(name domain.RepositoryName) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil {
		return 0
	}
	for _, it := range s.j.Items {
		if it.Name == string(name) {
			return it.Attempts
		}
	}
	return 0
}

// begin marks a Work item as taken, so an interrupted run can tell it from one never started.
func (s *scanJournal) begin(name domain.RepositoryName) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil {
		return nil
	}
	for i := range s.j.Items {
		if s.j.Items[i].Name == string(name) {
			s.j.Items[i].Status = runjournal.InProgress
		}
	}
	if err := s.j.Save(); err != nil {
		return fmt.Errorf("save Run journal: %w", err)
	}
	return nil
}

// finish ends the run's ownership of a journal that is kept: it clears the owner so the next run may
// resume or discard it. A journal already removed stays removed.
func (s *scanJournal) finish() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil || s.removed {
		return nil
	}
	s.j.Release()
	if err := s.j.Save(); err != nil {
		return fmt.Errorf("save Run journal: %w", err)
	}
	return nil
}

// interrupt returns in-flight Work items to pending and keeps the journal for --resume.
func (s *scanJournal) interrupt() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil {
		return nil
	}
	s.j.ReturnInFlightToPending()
	if err := s.j.Save(); err != nil {
		return fmt.Errorf("save Run journal: %w", err)
	}
	return nil
}

// record saves one Repository's outcome after the retry policy has run. A Repository that could not be
// opened for good (a missing clone, a permanent open error) is recorded as Failed at once, with its
// Problem as the reason. A Retryable failure (a busy Repository, a git lock or transient IO error, a
// rate-limited call) was already tried up to 3 times by the caller; if it outlasted them, extractErr is
// that error and the item is Failed with it, and the run goes on with the other Repositories. Any other
// extractErr is a permanent extraction error: the item is Failed at once and the run goes on with the others.
// attempts is how many times the Repository was tried in this run.
func (s *scanJournal) record(name domain.RepositoryName, res RepositoryScan, attempts int, extractErr error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil {
		return nil
	}
	for i := range s.j.Items {
		it := &s.j.Items[i]
		if it.Name != string(name) {
			continue
		}
		it.Attempts += attempts
		switch {
		case extractErr != nil:
			it.Status, it.Reason = runjournal.Failed, extractErr.Error()
		case res.Problem != "":
			it.Status, it.Reason = runjournal.Failed, res.Problem
		default:
			raw, err := json.Marshal(res)
			if err != nil {
				return fmt.Errorf("save the result of %s: %w", name, err)
			}
			it.Status, it.Result = runjournal.Done, raw
		}
	}
	if err := s.j.Save(); err != nil {
		return fmt.Errorf("save Run journal: %w", err)
	}
	return nil
}

// remove deletes the journal after a run with no failures.
func (s *scanJournal) remove() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.j == nil {
		return nil
	}
	if err := s.j.Remove(); err != nil {
		return err
	}
	s.removed = true
	return nil
}
