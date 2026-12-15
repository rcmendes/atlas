// Package enrich is the enrich use case: it lists, applies and writes Unit profiles on the Map.
package enrich

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/rcmendes/atlas/internal/config"
	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/mapwriter"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/retry"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// journalKind names the Run journal of an Enrichment run.
const journalKind = "enrich"

// ErrNoMap is returned when the Workspace has no Map yet.
var ErrNoMap = errors.New("no Map found: run atlas scan first")

// pendingUnit is a Map Unit plus why its Unit profile is pending; the embedded MapUnit carries the context
// (Components, Interfaces, relationships, Conflicts, Requirements, the stored profile) without a drifting copy.
type pendingUnit struct {
	core.MapUnit
	Reason string `json:"reason"`
}

// Selection widens what enrich lists or rewrites beyond missing and stale Unit profiles: every Unit (All) or the
// named ones (Units). Descriptor-owned profiles are never selected.
type Selection struct {
	All   bool
	Units []domain.UnitKey
}

// Pending lists Units whose Unit profile is missing, stale or selected, with the context an agent needs.
func Pending(ws string, sel Selection, stdout, stderr io.Writer, log *slog.Logger) error {
	m, ok := mapwriter.Read(ws)
	if !ok {
		return ErrNoMap
	}
	units, err := pendingUnits(m, sel)
	if err != nil {
		return err
	}
	summarize(stderr, units, len(m.Units))
	out := struct {
		Units     []pendingUnit         `json:"units"`
		DocsDrift []docsDrift           `json:"docsDrift"`
		Glossary  []domain.GlossaryTerm `json:"glossary"`
	}{Units: units, DocsDrift: docsDrifts(m), Glossary: m.Glossary()}
	if len(out.DocsDrift) > 0 {
		fmt.Fprintf(stderr, "%d Unit profiles were written before their Repository's Root docs changed (docsDrift; optional, not stale)\n", len(out.DocsDrift))
	}
	log.Info("enrich pending", "workspace", ws, "units", len(out.Units))
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// summarize tells a terminal user how many Units are pending and, when none, how to force a rewrite.
func summarize(w io.Writer, pending []pendingUnit, total int) {
	n := map[string]int{}
	for _, u := range pending {
		n[u.Reason]++
	}
	fmt.Fprintf(w, "%d of %d Units pending (%d missing, %d stale, %d requested)", len(pending), total, n["missing"], n["stale"], n["requested"])
	if len(pending) == 0 {
		fmt.Fprint(w, "; all profiles current; --all or --unit <key> rewrites them")
	}
	fmt.Fprintln(w)
}

// pendingUnits lists the Units whose Unit profile is missing or stale, plus the selected ones ("requested").
func pendingUnits(m mapwriter.Map, sel Selection) ([]pendingUnit, error) {
	chosen := map[domain.UnitKey]bool{}
	for _, k := range sel.Units {
		chosen[k] = true
	}
	for _, u := range m.Units {
		delete(chosen, u.Key)
	}
	for k := range chosen {
		return nil, fmt.Errorf("unknown unit %q: not in the Map", k)
	}
	units := []pendingUnit{}
	for _, u := range m.Units {
		reason := core.ProfileProblem(u)
		if reason == "" && (sel.All || slices.Contains(sel.Units, u.Key)) && (u.Profile == nil || u.Profile.Provenance != domain.Descriptor) {
			reason = "requested"
		}
		if reason != "" {
			units = append(units, pendingUnit{MapUnit: withoutLinks(u), Reason: reason})
		}
	}
	return units, nil
}

// withoutLinks drops every link and line from a copy of the Unit, so Enrichment sees names only (ADR 0013).
// The slices are copied: the Map itself is written back after Run.
func withoutLinks(u core.MapUnit) core.MapUnit {
	u.EntryPoints = unlinkedEntryPoints(u.EntryPoints)
	u.Requirements = unlinkedRequirements(u.Requirements)
	u.Facts = slices.Clone(u.Facts)
	for i := range u.Facts {
		u.Facts[i].EntryPoints = unlinkedEntryPoints(u.Facts[i].EntryPoints)
	}
	u.Components = slices.Clone(u.Components)
	for i := range u.Components {
		u.Components[i].Requirements = unlinkedRequirements(u.Components[i].Requirements)
	}
	return u
}

func unlinkedEntryPoints(in []domain.EntryPoint) []domain.EntryPoint {
	out := slices.Clone(in)
	for i := range out {
		out[i].URL = ""
		out[i].Source.Line = 0
	}
	return out
}

func unlinkedRequirements(in []domain.RequirementEntry) []domain.RequirementEntry {
	out := slices.Clone(in)
	for i := range out {
		out[i].URL, out[i].Hint = "", ""
	}
	return out
}

// Apply validates a Unit profile read as JSON and stores it on the Unit.
// A Unit that an Agent mode run holds as a Work item is refused here: only the holder of its Lease may
// apply it (ApplyClaimed).
func Apply(ws string, key domain.UnitKey, stdin io.Reader, log *slog.Logger) error {
	return ApplyClaimed(ws, key, "", time.Now, stdin, log)
}

// applyUnit reads the Map, stores the validated Unit profile on the Unit and writes the Map back, as the
// only writer: the lock makes concurrent applies take turns, so none overwrites another's profile.
func applyUnit(ws string, key domain.UnitKey, in io.Reader) error {
	return runjournal.WithLock(ws, "enrich-map", func() error { return applyUnitLocked(ws, key, in) })
}

func applyUnitLocked(ws string, key domain.UnitKey, in io.Reader) error {
	m, ok := mapwriter.Read(ws)
	if !ok {
		return ErrNoMap
	}
	i := -1
	for j, u := range m.Units {
		if u.Key == key {
			i = j
		}
	}
	if i < 0 {
		return fmt.Errorf("unknown unit %q: not in the Map", key)
	}
	if err := applyProfileJSON(&m.Units[i], in, core.GlossaryHash(m.Glossary()), docHashesOf(m, m.Units[i])); err != nil {
		return err
	}
	return mapwriter.Write(ws, m.Repositories, m.Units, m.History)
}

// invalidProfileError is a reply that is not a valid Unit profile: the JSON schema, the Component sections or
// the secret checks refused it. A Descriptor-stated profile refusal is not one: it is permanent.
// Enrichment treats an invalidProfileError as a Retryable failure, since asking the model again may pass.
type invalidProfileError struct{ err error }

func (e *invalidProfileError) Error() string { return e.err.Error() }
func (e *invalidProfileError) Unwrap() error { return e.err }

// applyProfileJSON is the one validated path into a Unit profile: strict schema, Component sections, secret checks.
func applyProfileJSON(u *core.MapUnit, in io.Reader, glossaryHash string, docHashes map[string]string) error {
	var p domain.UnitProfile
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return &invalidProfileError{fmt.Errorf("invalid unit profile JSON: %w", err)}
	}
	if err := core.ApplyProfile(u, p, glossaryHash); err != nil {
		if errors.Is(err, core.ErrDescriptorProfile) {
			return err // permanent: asking the model again cannot change who states the profile
		}
		return &invalidProfileError{fmt.Errorf("invalid unit profile for %s: %w", u.Key, err)}
	}
	u.Profile.DocHashes = docHashes
	return nil
}

// docHashesOf is the current Root docs hashes of the Unit's Repository.
func docHashesOf(m mapwriter.Map, u core.MapUnit) map[string]string {
	for _, r := range m.Repositories {
		if r.Name == u.Repository {
			return r.DocHashes
		}
	}
	return nil
}

// docsDrift is a Unit whose profile was written before its Repository's Root docs changed: a hint, never a stale reason.
type docsDrift struct {
	Unit       domain.UnitKey        `json:"unit"`
	Repository domain.RepositoryName `json:"repository"`
	Changed    []string              `json:"changed"`
}

// docsDrifts lists Units with a stored Unit profile whose recorded Root docs hashes differ from the Repository's current
// ones. A profile with no recorded hashes (written before they existed, or in a Repository with no Root docs) gets no hint.
func docsDrifts(m mapwriter.Map) []docsDrift {
	out := []docsDrift{}
	for _, u := range m.Units {
		if u.Profile == nil || u.Profile.Provenance == domain.Descriptor || len(u.Profile.DocHashes) == 0 {
			continue
		}
		cur := docHashesOf(m, u)
		var changed []string
		for f, h := range u.Profile.DocHashes {
			if cur[f] != h {
				changed = append(changed, f)
			}
		}
		for f := range cur {
			if _, ok := u.Profile.DocHashes[f]; !ok {
				changed = append(changed, f)
			}
		}
		if len(changed) > 0 {
			sort.Strings(changed)
			out = append(out, docsDrift{Unit: u.Key, Repository: u.Repository, Changed: changed})
		}
	}
	return out
}

// Options says what to do with the Run journal of an earlier, unfinished run.
type Options struct {
	// Resume continues the unfinished run, trying again only its unfinished and failed Units.
	Resume bool
	// Fresh discards the unfinished run's Run journal and queues every pending Unit again.
	Fresh bool
	// Retry is the policy for a Unit whose Enrichment fails with a Retryable failure; the zero value is the
	// shared policy of a real run (3 attempts with backoff). Tests replace its Wait so none sleeps.
	Retry retry.Policy
	// Jobs is how many Units are enriched at once; 0 means DefaultJobs. The pool does not adapt to rate limits:
	// a rate limit is a Retryable failure with backoff.
	Jobs int
	// Progress receives one Event per Work item step of the run, for a live display; nil means none. Workers
	// call it concurrently, so it must be safe for concurrent use.
	Progress func(Event)
}

// EventKind says what happened to a Unit's Work item.
type EventKind int

const (
	// Queued is sent once, when the run's Work items are queued; Event.Total is how many.
	Queued EventKind = iota
	// Started is a worker taking a Unit.
	Started
	// Retried is a worker asking the provider again after a Retryable failure; Event.Attempt is the new
	// attempt number (2 for the first retry) and Event.Reason the failure that caused it.
	Retried
	// Finished is a Unit whose profile was written.
	Finished
	// Failed is a Unit recorded as failed in the Run journal; Event.Attempt is how many times it was tried in
	// this run and Event.Reason says why.
	Failed
	// Reused is a Unit whose Work item an earlier run of a resumed Enrichment already finished (or that no
	// longer needs a profile): it counts as done without being asked again.
	Reused
)

// Event is one step of a Unit's Work item, or the queueing of all of them, as seen by Options.Progress.
type Event struct {
	Kind    EventKind
	Unit    domain.UnitKey
	Total   int
	Attempt int
	Reason  string
	// Prior is how many attempts the Run journal already held for the Unit from earlier runs of a resumed
	// Enrichment; it is sent on Started, Retried, Reused and Failed so a display can match the journal's totals.
	Prior int
}

func (o Options) emit(e Event) {
	if o.Progress != nil {
		o.Progress(e)
	}
}

// Run writes missing and stale Unit profiles through the configured provider, one Unit at a time.
func Run(ctx context.Context, ws string, sel Selection, newProvider func(core.Enrichment) (ports.ProfileProvider, error), opts Options, stdout, stderr io.Writer, log *slog.Logger) (err error) {
	cfg, err := config.Load(ws)
	if err != nil {
		return err
	}
	m, ok := mapwriter.Read(ws)
	if !ok {
		return ErrNoMap
	}
	glossary := m.Glossary()
	pending, err := pendingUnits(m, sel)
	if err != nil {
		return err
	}
	// The summary comes first, so a missing provider still shows what is pending.
	summarize(stderr, pending, len(m.Units))
	provider, err := newProvider(cfg.Enrichment)
	if err != nil {
		if opts.Fresh {
			// No API key (Agent mode users have none) must not keep --fresh from discarding the Run journal.
			return discardWithoutProvider(ws, err, stderr)
		}
		return err
	}
	jobs, err := poolSize(opts.Jobs)
	if err != nil {
		return err
	}
	log.Info("enrich run started", "workspace", ws, "pending", len(pending))
	names := make([]string, len(pending))
	for i, pu := range pending {
		names[i] = string(pu.Key)
	}
	j, err := startJournal(ws, m, names, opts)
	if err != nil {
		return err
	}
	// Whatever ends the run, a panic included, the journal must not stay owned by this process: a dead run
	// would otherwise refuse the next one. Paths that settle the journal themselves set settled.
	settled := false
	defer func() {
		if settled {
			return
		}
		j.ReturnInFlightToPending()
		j.Release()
		rerr := saveJournal(ws, j)
		switch {
		case rerr == nil:
		case errors.Is(rerr, errTakenOver):
			// The journal on disk is an agent run's now: its Leases stay as they are.
		default:
			// During a panic the return value is moot, so the failure is logged as well.
			log.Error("release the Run journal", "error", rerr)
			err = errors.Join(err, rerr)
		}
	}()
	r := &runState{ws: ws, j: j, stdout: stdout, log: log}
	var todo []int
	for i := range j.Items {
		if j.Items[i].Status == runjournal.Pending {
			todo = append(todo, i)
		}
	}
	// Like a scan, the display counts every Work item of the run, those a resume found already done included.
	opts.emit(Event{Kind: Queued, Total: len(j.Items)})
	for i := range j.Items {
		if j.Items[i].Status == runjournal.Done {
			opts.emit(Event{Kind: Reused, Unit: domain.UnitKey(j.Items[i].Name), Prior: j.Items[i].Attempts})
		}
	}
	r.enrichAll(ctx, todo, jobs, func(i int) error {
		return r.enrichOne(ctx, i, m, glossary, provider, opts)
	})
	if r.panicked != nil {
		panic(r.panicked)
	}
	if r.err != nil {
		return r.err
	}
	if ctx.Err() != nil && r.unfinished() {
		// An interrupt is not a failure of a Unit: the Units in flight go back to the queue for --resume.
		settled = true
		j.ReturnInFlightToPending()
		j.Release()
		if err := saveJournal(ws, j); err != nil {
			return err
		}
		return ctx.Err()
	}
	failed, wrote := r.failed, r.wrote
	log.Info("enrich run finished", "enriched", wrote, "failed", len(failed))
	slices.SortFunc(failed, func(a, b failure) int { return a.index - b.index })
	settled = true
	if len(failed) == 0 {
		return updateJournal(ws, j, j.Remove)
	}
	j.Release()
	if err := saveJournal(ws, j); err != nil {
		return err
	}
	lines := make([]string, len(failed))
	for i, f := range failed {
		lines[i] = f.line
	}
	return &UnitsFailedError{count: len(failed), lines: lines}
}

// UnitsFailedError ends an Enrichment run in which some Units failed while the others were written: the caller
// still has profiles to commit before it reports the failure.
type UnitsFailedError struct {
	count int
	lines []string
}

// Error lists the failed Units, one per line, each with its reason.
func (e *UnitsFailedError) Error() string {
	return fmt.Sprintf("%d unit(s) not enriched:\n%s", e.count, strings.Join(e.lines, "\n"))
}
