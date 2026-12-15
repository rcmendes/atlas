package enrich

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/mapwriter"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// afterJournalRead is a test seam: startJournal calls it after reading the Run journal and before saving its
// own, the window a competing writer must not be able to use.
var afterJournalRead = func() {}

// startJournal opens the Run journal of an Enrichment run and queues the named Units as Work items. A
// journal left by an earlier run is refused unless opts says to resume or discard it; a running process
// that owns it refuses the run outright. A resumed journal keeps the Units it finished, and puts the
// unfinished and failed ones back to pending; the Units it names that the Map no longer holds are dropped.
//
// The whole read-modify-save runs under the enrich-journal lock, so a concurrent claim cannot create or
// update the journal in between and have its Lease erased by this run's save.
func startJournal(ws string, m mapwriter.Map, names []string, opts Options) (*runjournal.Journal, error) {
	if opts.Resume && opts.Fresh {
		return nil, errors.New("--resume and --fresh cannot be used together: --resume continues the unfinished run, --fresh discards it")
	}
	var j *runjournal.Journal
	err := WithJournalLock(ws, func() (err error) {
		j, err = startJournalLocked(ws, m, names, opts)
		return err
	})
	if err != nil {
		return nil, err
	}
	return j, nil
}

func startJournalLocked(ws string, m mapwriter.Map, names []string, opts Options) (*runjournal.Journal, error) {
	path, err := runjournal.Path(ws, journalKind)
	if err != nil {
		return nil, err
	}
	if err := refuseDuringScan(ws, "starting an Enrichment run"); err != nil {
		return nil, err
	}
	j := runjournal.New(path, journalKind, ws, names)
	old, readErr := runjournal.Read(path)
	afterJournalRead()
	if readErr == nil && old.Active() {
		return nil, fmt.Errorf("another Enrichment run of this Workspace is running (%s, %s): wait for it to finish", old.Holder(), old.Summary())
	}
	if opts.Fresh {
		if err := j.Remove(); err != nil {
			return nil, fmt.Errorf("discard the Run journal: %w", err)
		}
	} else {
		switch {
		case errors.Is(readErr, os.ErrNotExist):
		case readErr != nil:
			return nil, fmt.Errorf("%w; run atlas enrich --fresh to discard it", readErr)
		case !opts.Resume:
			return nil, fmt.Errorf("an unfinished Run journal exists for this Workspace (%s): run atlas enrich --resume to continue it or atlas enrich --fresh to discard it", old.Summary())
		default:
			old.Agent = false // an API run takes over: its applies are not guarded by Leases
			old.ReturnInFlightToPending()
			old.RetryFailed()
			old.Items = unitsStillInMap(old.Items, m)
			j = old
		}
	}
	j.Claim()
	if err := j.Save(); err != nil {
		return nil, fmt.Errorf("save Run journal: %w", err)
	}
	return j, nil
}

// discardWithoutProvider is --fresh for a user with no provider (no API key, as in Agent mode): it only
// discards the Run journal, under the enrich-journal lock and refusing while a run is active, and says so.
// Nothing is run, so the missing provider is reported on stderr rather than as a failure; when there was no
// journal to discard, the provider error stands.
func discardWithoutProvider(ws string, providerErr error, stderr io.Writer) error {
	discarded := false
	err := WithJournalLock(ws, func() error {
		path, err := runjournal.Path(ws, journalKind)
		if err != nil {
			return err
		}
		old, readErr := runjournal.Read(path)
		if errors.Is(readErr, os.ErrNotExist) {
			return nil
		}
		// An unreadable journal is discarded too: --fresh is how a user gets rid of it.
		if readErr == nil && old.Active() {
			return fmt.Errorf("another Enrichment run of this Workspace is running (%s, %s): wait for it to finish", old.Holder(), old.Summary())
		}
		if err := runjournal.New(path, journalKind, ws, nil).Remove(); err != nil {
			return fmt.Errorf("discard the Run journal: %w", err)
		}
		discarded = true
		return nil
	})
	if err != nil {
		return err
	}
	if !discarded {
		return providerErr
	}
	fmt.Fprintf(stderr, "discarded the Run journal of the unfinished Enrichment run; no new run was started: %v\n", providerErr)
	return nil
}

// unitsStillInMap keeps the Work items whose Unit is still in the Map and does not state its profile in a
// Descriptor: a Descriptor-stated profile is never queued, even when it appeared after the run was queued.
func unitsStillInMap(items []runjournal.Item, m mapwriter.Map) []runjournal.Item {
	var kept []runjournal.Item
	for _, it := range items {
		for _, u := range m.Units {
			if string(u.Key) == it.Name {
				if u.Profile != nil && u.Profile.Provenance == domain.Descriptor {
					break
				}
				kept = append(kept, it)
				break
			}
		}
	}
	return kept
}

// queuedUnit is the Unit of a Work item with the context Enrichment gives the provider; ok is false when
// the Map no longer holds it.
func queuedUnit(m mapwriter.Map, name string) (pendingUnit, bool) {
	for _, u := range m.Units {
		if string(u.Key) != name {
			continue
		}
		if u.Profile != nil && u.Profile.Provenance == domain.Descriptor {
			return pendingUnit{}, false
		}
		reason := core.ProfileProblem(u)
		if reason == "" {
			reason = "requested"
		}
		return pendingUnit{MapUnit: withoutLinks(u), Reason: reason}, true
	}
	return pendingUnit{}, false
}

// errTakenOver is returned when the Run journal on disk is no longer the API run's own.
var errTakenOver = errors.New("the Run journal was taken over by an agent run while this Enrichment run was going: stopping so its Leases are kept")

// updateJournal runs one journal update of the API run under the enrich-journal lock: it re-reads the
// journal on disk first and refuses to write over one an agent run has taken (Agent mode), so a concurrent
// claim's Leases are never lost. save writes j (or removes it); it is called only when the check passes.
func updateJournal(ws string, j *runjournal.Journal, save func() error) error {
	return WithJournalLock(ws, func() error {
		path, err := runjournal.Path(ws, journalKind)
		if err != nil {
			return err
		}
		disk, err := runjournal.Read(path)
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			return err
		case disk.Agent:
			return errTakenOver
		}
		return save()
	})
}

func saveJournal(ws string, j *runjournal.Journal) error {
	return updateJournal(ws, j, func() error {
		if err := j.Save(); err != nil {
			return fmt.Errorf("save Run journal: %w", err)
		}
		return nil
	})
}
