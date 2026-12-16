package enrich

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/mapwriter"
	"github.com/rcmendes/atlas/internal/retry"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// journalLock names the lock that makes every read-modify-write of the Enrichment Run journal take turns
// across processes: agent claim, apply and fail, the API run's journal updates, and a scan's start (its
// Enrichment-activity check and its own journal save; an API run's start also checks for a running scan, and so
// does an apply). Lock order: enrich-journal first, then enrich-map (the Map lock, taken inside by apply),
// never the reverse; nothing takes enrich-journal while holding enrich-map. A scan takes enrich-map alone,
// around its Map write, after it has released enrich-journal.
const journalLock = "enrich-journal"

// mapLock names the lock that makes every write of the Map by Enrichment (an apply) and by a scan take turns.
const mapLock = "enrich-map"

// WithMapLock runs fn holding the Map lock of the Workspace in ws: the lock an apply takes around its
// read-modify-write of the Map. A scan takes it around its Map write, so the two can never interleave.
// Lock order: enrich-journal first, then enrich-map; a caller of WithMapLock must not take enrich-journal
// inside fn.
func WithMapLock(ws string, fn func() error) error {
	return runjournal.WithLock(ws, mapLock, fn)
}

// WithJournalLock runs fn holding the Enrichment journal lock of the Workspace in ws. A scan uses it to
// make its Lease check and its journal save one step against a concurrent claim.
func WithJournalLock(ws string, fn func() error) error {
	return runjournal.WithLock(ws, journalLock, fn)
}

// scanActive reports whether a scan of the Workspace is running (its Run journal is owned by a live process).
func scanActive(ws string) (*runjournal.Journal, bool, error) {
	path, err := runjournal.Path(ws, "scan")
	if err != nil {
		return nil, false, err
	}
	j, err := runjournal.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return j, j.Active(), nil
}

// refuseDuringScan is the error for something that writes the Map while a scan of the Workspace is running,
// or nil. Callers hold the enrich-journal lock, which is the lock a starting scan takes to check for them.
func refuseDuringScan(ws, doing string) error {
	sj, active, err := scanActive(ws)
	if err != nil {
		return err
	}
	if active {
		return fmt.Errorf("a scan of this Workspace is running (%s, %s): wait for it to finish before %s", sj.Holder(), sj.Summary(), doing)
	}
	return nil
}

// defaultLease is how long a claim holds a Unit when the caller names no length.
const defaultLease = 30 * time.Minute

// AgentOptions tune the Agent mode commands: how long a Lease lasts, the retry policy for a Unit whose
// Enrichment fails, and the clock (tests replace it so no test sleeps).
type AgentOptions struct {
	Lease time.Duration
	Retry retry.Policy
	Now   func() time.Time
	// Selection widens what claim queues, beyond missing and stale Unit profiles, to every Unit (All) or the
	// named ones (Units). It applies only when claim creates the agent Run journal.
	Selection Selection
	// RetryFailed makes claim put the Units that failed for good in the agent Run journal back in the queue,
	// with their attempts counted afresh. Without it a failed Unit stays failed, so a claim loop ends.
	RetryFailed bool
}

func (o AgentOptions) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

// failedUnit is a Unit whose Enrichment failed for good, reported by claim.
type failedUnit struct {
	Unit     string `json:"unit"`
	Reason   string `json:"reason"`
	Attempts int    `json:"attempts"`
}

// Claim hands the caller the next pending Unit with its context and a Lease, as JSON on stdout; the
// Lease's token is what apply and fail must present. With no Unit pending it says so on stderr and prints
// a null unit, and succeeds. The first claim queues the pending Units as Work items in the Run journal.
func Claim(ws string, opts AgentOptions, stdout, stderr io.Writer, log *slog.Logger) error {
	return runjournal.WithLock(ws, journalLock, func() error { return claimLocked(ws, opts, stdout, stderr, log) })
}

func claimLocked(ws string, opts AgentOptions, stdout, stderr io.Writer, log *slog.Logger) error {
	m, ok := mapwriter.Read(ws)
	if !ok {
		return ErrNoMap
	}
	if err := refuseDuringScan(ws, "claiming a Unit"); err != nil {
		return err
	}
	now := opts.now()
	lease := opts.Lease
	if lease <= 0 {
		lease = defaultLease
	}
	path, err := runjournal.Path(ws, journalKind)
	if err != nil {
		return err
	}
	selected := opts.Selection.All || len(opts.Selection.Units) > 0
	pending, err := pendingUnits(m, opts.Selection)
	if err != nil {
		return err
	}
	j, err := runjournal.Read(path)
	created := false
	switch {
	case errors.Is(err, os.ErrNotExist):
		if len(pending) == 0 {
			return emitClaim(stdout, stderr, nil, nil, nil, nil, "no Unit pending: all profiles current")
		}
		j = runjournal.New(path, journalKind, ws, nil)
		j.Agent = true
		created = true
	case err != nil:
		return fmt.Errorf("%w; run atlas enrich --fresh to discard it", err)
	case !j.Agent:
		if j.ActiveAt(now) {
			return fmt.Errorf("another Enrichment run of this Workspace is running (%s, %s): wait for it to finish", j.Holder(), j.Summary())
		}
		return fmt.Errorf("an unfinished Run journal of an API run exists for this Workspace (%s): run atlas enrich --resume to continue it or atlas enrich --fresh to discard it", j.Summary())
	case j.ProcessRunning():
		return fmt.Errorf("another Enrichment run of this Workspace is running (%s, %s): wait for it to finish", j.Holder(), j.Summary())
	}
	if selected && !created {
		return fmt.Errorf("--all and --unit choose Units only when a run starts, and an agent Run journal already exists for this Workspace (%s): finish it with atlas enrich claim, or discard it with atlas enrich --fresh and claim again", j.Summary())
	}
	j.ExpireLeases(now)
	if opts.RetryFailed {
		retryFailedUnits(j)
	}
	j.Items = unitsStillInMap(j.Items, m)
	queued := map[string]bool{}
	for _, it := range j.Items {
		queued[it.Name] = true
	}
	for _, pu := range pending {
		if !queued[string(pu.Key)] {
			j.Items = append(j.Items, runjournal.Item{Name: string(pu.Key), Status: runjournal.Pending})
		}
	}
	if len(j.Items) == 0 {
		return errors.Join(j.Remove(), emitClaim(stdout, stderr, nil, nil, nil, nil, "no Unit pending: all profiles current"))
	}
	failed := failures(j)
	for i := range j.Items {
		it := &j.Items[i]
		if it.Status != runjournal.Pending || (it.NotBefore != nil && it.NotBefore.After(now)) {
			continue
		}
		pu, ok := queuedUnit(m, it.Name)
		if !ok {
			continue
		}
		token, err := newToken()
		if err != nil {
			return err
		}
		it.Status, it.NotBefore = runjournal.InProgress, nil
		it.Lease = &runjournal.Lease{Token: token, Until: now.Add(lease)}
		if err := j.Save(); err != nil {
			return fmt.Errorf("save Run journal: %w", err)
		}
		log.Info("unit claimed", "unit", pu.Key, "workspace", ws)
		return emitClaim(stdout, stderr, &pu, m.Glossary(), it.Lease, failed, "")
	}
	if err := j.Save(); err != nil {
		return fmt.Errorf("save Run journal: %w", err)
	}
	msg := "no Unit pending: " + waiting(j)
	if len(failed) > 0 {
		msg += "; atlas enrich claim --retry-failed puts the failed Units back in the queue"
	}
	return emitClaim(stdout, stderr, nil, nil, nil, failed, msg)
}

// retryFailedUnits puts the failed Work items of an agent Run journal back in the queue with their attempts
// counted afresh, so a Unit that failed for good gets the full retry policy again.
func retryFailedUnits(j *runjournal.Journal) {
	for i := range j.Items {
		if j.Items[i].Status == runjournal.Failed {
			j.Items[i].Attempts = 0
		}
	}
	j.RetryFailed()
}

// waiting says what the Work items that are not claimable are doing, for the "no Unit pending" message.
func waiting(j *runjournal.Journal) string {
	n := map[runjournal.Status]int{}
	for _, it := range j.Items {
		n[it.Status]++
	}
	return fmt.Sprintf("%d claimed by agents, %d waiting to be retried, %d done, %d failed", n[runjournal.InProgress], n[runjournal.Pending], n[runjournal.Done], n[runjournal.Failed])
}

func failures(j *runjournal.Journal) []failedUnit {
	var out []failedUnit
	for _, it := range j.Items {
		if it.Status == runjournal.Failed {
			out = append(out, failedUnit{Unit: it.Name, Reason: it.Reason, Attempts: it.Attempts})
		}
	}
	return out
}

func emitClaim(stdout, stderr io.Writer, pu *pendingUnit, glossary []domain.GlossaryTerm, lease *runjournal.Lease, failed []failedUnit, message string) error {
	if message != "" {
		fmt.Fprintln(stderr, message)
	}
	out := struct {
		Unit     *pendingUnit          `json:"unit"`
		Glossary []domain.GlossaryTerm `json:"glossary,omitempty"`
		Lease    *runjournal.Lease     `json:"lease,omitempty"`
		Failed   []failedUnit          `json:"failed,omitempty"`
	}{pu, glossary, lease, failed}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func newToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("make a Lease token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// claimOf finds the Work item for key in an Agent mode journal and checks the caller holds it: token must be
// the one claim handed out, and its Lease unexpired. It returns the item's index, or -1 when the Unit is not
// a Work item of an Agent mode journal at all and the caller presented no token (a manual apply). Anything
// else the caller may not touch is an error saying the Unit is not claimed by the caller.
func claimOf(j *runjournal.Journal, key domain.UnitKey, token string, now time.Time) (int, error) {
	if j == nil || !j.Agent {
		if token != "" {
			return -1, fmt.Errorf("unit %q is not claimed by this caller: no agent run is in progress", key)
		}
		return -1, nil
	}
	for i, it := range j.Items {
		if it.Name != string(key) {
			continue
		}
		if token == "" || it.Status != runjournal.InProgress || it.Lease == nil || it.Lease.Token != token {
			return -1, fmt.Errorf("unit %q is not claimed by this caller: run atlas enrich claim to take a Unit", key)
		}
		if it.Lease.Expired(now) {
			return -1, fmt.Errorf("the lease on unit %q expired: it went back to the queue, so run atlas enrich claim again", key)
		}
		return i, nil
	}
	if token != "" {
		return -1, fmt.Errorf("unit %q is not claimed by this caller: it is not in the agent run", key)
	}
	return -1, nil
}

func readJournal(ws string) (*runjournal.Journal, error) {
	path, err := runjournal.Path(ws, journalKind)
	if err != nil {
		return nil, err
	}
	j, err := runjournal.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return j, err
}

// ApplyClaimed is Apply for an agent that claimed the Unit: token is the Lease token claim returned. While an
// Agent mode run holds the Unit as a Work item, only the holder of its unexpired Lease may apply; a profile
// that is applied completes the Work item, and the last one removes the Run journal when nothing failed.
func ApplyClaimed(ws string, key domain.UnitKey, token string, now func() time.Time, stdin io.Reader, log *slog.Logger) error {
	return runjournal.WithLock(ws, journalLock, func() error {
		if err := refuseDuringScan(ws, "applying a Unit profile"); err != nil {
			return err
		}
		j, err := readJournal(ws)
		if err != nil {
			return err
		}
		i, err := claimOf(j, key, token, AgentOptions{Now: now}.now())
		if err != nil {
			return err
		}
		if err := applyUnit(ws, key, stdin); err != nil {
			return err
		}
		log.Info("unit profile applied", "unit", key, "workspace", ws)
		if i < 0 {
			return nil
		}
		j.Items[i].Status, j.Items[i].Lease = runjournal.Done, nil
		for _, it := range j.Items {
			if it.Status != runjournal.Done {
				return j.Save()
			}
		}
		return j.Remove()
	})
}

// Fail records a failure of a Unit the caller claimed. A Retryable failure with attempts left puts the Unit
// back in the queue after a backoff; any other failure is recorded as failed and reported by the next claim.
func Fail(ws string, key domain.UnitKey, token, reason string, retryable bool, opts AgentOptions, stdout io.Writer, log *slog.Logger) error {
	if reason == "" {
		return errors.New("fail needs a --reason saying why the Unit was not enriched")
	}
	return runjournal.WithLock(ws, journalLock, func() error {
		j, err := readJournal(ws)
		if err != nil {
			return err
		}
		now := opts.now()
		i, err := claimOf(j, key, token, now)
		if err != nil {
			return err
		}
		if i < 0 {
			return fmt.Errorf("unit %q is not claimed by this caller: fail needs the lease token from atlas enrich claim", key)
		}
		it := &j.Items[i]
		it.Attempts++
		it.Reason, it.Lease = reason, nil
		if retryable && it.Attempts < opts.Retry.MaxAttempts() {
			wait := opts.Retry.BackoffAfter(it.Attempts)
			at := now.Add(wait)
			it.Status, it.NotBefore = runjournal.Pending, &at
			fmt.Fprintf(stdout, "unit %s failed (attempt %d of %d), queued to retry in %s\n", key, it.Attempts, opts.Retry.MaxAttempts(), wait)
		} else {
			it.Status = runjournal.Failed
			fmt.Fprintf(stdout, "unit %s failed after %d attempt(s), recorded: %s\n", key, it.Attempts, reason)
		}
		log.Warn("unit enrichment failed", "unit", key, "reason", reason, "retryable", retryable, "status", it.Status)
		return j.Save()
	})
}

// Active says who keeps an Enrichment run of the Workspace active, for a refusal message, or "" when none
// does: a running process owns its Run journal (API mode), or an agent holds an unexpired Lease (Agent
// mode). A scan is refused while one is active, so a scan and Enrichment never write one Map.
func Active(ws string, now func() time.Time) (string, error) {
	j, err := readJournal(ws)
	if err != nil || j == nil {
		return "", err
	}
	at := AgentOptions{Now: now}.now()
	if !j.ActiveAt(at) {
		return "", nil
	}
	return fmt.Sprintf("%s, %s", j.Holder(), j.Summary()), nil
}

// LeaseHeld reports whether an agent holds an unexpired Lease on a Unit of the Workspace, which makes a
// scan of it wait: a scan rewrites the Map the agents' profiles are being applied to.
func LeaseHeld(ws string, now func() time.Time) (bool, error) {
	j, err := readJournal(ws)
	if err != nil || j == nil {
		return false, err
	}
	return j.LeaseHeldAt(AgentOptions{Now: now}.now()), nil
}
