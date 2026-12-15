package enrich

import (
	"errors"
	"fmt"
	"os"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/mapwriter"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// startJournal opens the Run journal of an Enrichment run and queues the named Units as Work items. A
// journal left by an earlier run is refused unless opts says to resume or discard it; a running process
// that owns it refuses the run outright. A resumed journal keeps the Units it finished, and puts the
// unfinished and failed ones back to pending; the Units it names that the Map no longer holds are dropped.
func startJournal(ws string, m mapwriter.Map, names []string, opts Options) (*runjournal.Journal, error) {
	if opts.Resume && opts.Fresh {
		return nil, errors.New("--resume and --fresh cannot be used together: --resume continues the unfinished run, --fresh discards it")
	}
	path, err := runjournal.Path(ws, journalKind)
	if err != nil {
		return nil, err
	}
	j := runjournal.New(path, journalKind, ws, names)
	old, readErr := runjournal.Read(path)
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
