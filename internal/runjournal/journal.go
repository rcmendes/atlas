// Package runjournal keeps the Run journal of a scan on the machine, outside the Map: its Work items
// with their statuses and failures, and the results of those already finished.
package runjournal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Status is where a Work item stands.
type Status string

const (
	// Pending is a Work item not yet processed.
	Pending Status = "pending"
	// InProgress is a Work item a worker has taken and not yet finished.
	InProgress Status = "in_progress"
	// Done is a Work item whose result is saved in the journal.
	Done Status = "done"
	// Failed is a Work item that failed; Reason says why.
	Failed Status = "failed"
)

// Item is one Work item: a Repository of a scan.
type Item struct {
	Name     string          `json:"name"`
	Status   Status          `json:"status"`
	Attempts int             `json:"attempts,omitempty"`
	Reason   string          `json:"reason,omitempty"`
	Result   json.RawMessage `json:"result,omitempty"`
	// Lease is the hold an agent has on an in-progress Work item; nil for a Work item no agent holds.
	Lease *Lease `json:"lease,omitempty"`
	// NotBefore is the earliest time a Work item put back for a retry may be claimed again (the backoff).
	NotBefore *time.Time `json:"notBefore,omitempty"`
}

// Lease is the time-limited hold an agent has on a Work item. Token is the secret `claim` handed the
// agent: whoever presents it is the holder, since every agent call is a separate process.
type Lease struct {
	Token string    `json:"token"`
	Until time.Time `json:"until"`
}

// Expired reports whether the Lease has run out at now.
func (l Lease) Expired(now time.Time) bool { return !l.Until.After(now) }

// Owner is the process that is running a Run journal's run.
type Owner struct {
	PID int `json:"pid"`
}

// Journal is the Run journal of one run. It holds no API key, only Work items and their results.
type Journal struct {
	Kind      string `json:"kind"`
	Workspace string `json:"workspace"`
	// Basis fingerprints what the run was started from (for a scan, the Workspace settings), so a
	// resumed run can tell that its saved results no longer apply.
	Basis string `json:"basis,omitempty"`
	Items []Item `json:"items"`
	// Agent marks a journal whose Work items agents claim with a Lease (Agent mode), so a Unit profile is
	// applied only by the holder of its Lease.
	Agent bool `json:"agent,omitempty"`
	// Owner is the process running the journal's run, and is nil once that run has ended; a journal
	// whose Owner is gone or dead was left by a run that failed, was interrupted or crashed.
	Owner *Owner `json:"owner,omitempty"`

	path string
}

// New returns a journal for the named Work items, all pending, to be saved at path.
func New(path, kind, workspace string, names []string) *Journal {
	j := &Journal{Kind: kind, Workspace: workspace, path: path}
	for _, n := range names {
		j.Items = append(j.Items, Item{Name: n, Status: Pending})
	}
	return j
}

// Claim records the calling process as the one running this journal's run.
func (j *Journal) Claim() { j.Owner = &Owner{PID: os.Getpid()} }

// Release clears the owner, as when the run has ended and the journal is kept for --resume.
func (j *Journal) Release() { j.Owner = nil }

// Active reports whether the run is still going: a running process owns the journal, or an agent holds an
// unexpired Lease. A process that has exited, or no owner, means the run is over, so the journal can be
// resumed or discarded. A process id reused by an unrelated process reads as active, which refuses a run
// rather than letting two overlap.
func (j *Journal) Active() bool { return j.ActiveAt(time.Now()) }

// ActiveAt is Active with the clock given.
func (j *Journal) ActiveAt(now time.Time) bool { return j.ProcessRunning() || j.LeaseHeldAt(now) }

// ProcessRunning reports whether the process that owns the journal is still running.
func (j *Journal) ProcessRunning() bool {
	if j.Owner == nil || j.Owner.PID <= 0 {
		return false
	}
	proc, err := os.FindProcess(j.Owner.PID)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

// LeaseHeldAt reports whether any in-progress Work item has a Lease that has not expired at now.
func (j *Journal) LeaseHeldAt(now time.Time) bool {
	for _, it := range j.Items {
		if it.Status == InProgress && it.Lease != nil && !it.Lease.Expired(now) {
			return true
		}
	}
	return false
}

// Holder says who keeps the run active, for a refusal message: a process id, or the agents' Leases.
func (j *Journal) Holder() string {
	if j.ProcessRunning() {
		return fmt.Sprintf("process %d", j.Owner.PID)
	}
	return "an agent holds an unexpired lease"
}

// ExpireLeases puts every in-progress Work item whose Lease has expired at now back to pending, so the next
// claim returns it. It reports whether it changed anything.
func (j *Journal) ExpireLeases(now time.Time) bool {
	changed := false
	for i := range j.Items {
		if j.Items[i].Status == InProgress && j.Items[i].Lease != nil && j.Items[i].Lease.Expired(now) {
			j.Items[i].Status, j.Items[i].Lease = Pending, nil
			changed = true
		}
	}
	return changed
}

// ReturnInFlightToPending puts every in-progress Work item back to pending, as after an interrupt.
func (j *Journal) ReturnInFlightToPending() {
	for i := range j.Items {
		if j.Items[i].Status == InProgress {
			j.Items[i].Status, j.Items[i].Lease = Pending, nil
		}
	}
}

// RetryFailed puts every failed Work item back to pending, clearing its reason, so a resumed run tries it again.
func (j *Journal) RetryFailed() {
	for i := range j.Items {
		if j.Items[i].Status == Failed {
			j.Items[i].Status, j.Items[i].Reason, j.Items[i].NotBefore = Pending, "", nil
		}
	}
}

// Summary says in a few words how far the run got, for a message to a person.
func (j *Journal) Summary() string {
	done := 0
	for _, it := range j.Items {
		if it.Status == Done {
			done++
		}
	}
	return fmt.Sprintf("%d of %d done", done, len(j.Items))
}

// Root is the folder holding the Run journals of this machine's user: runs/ in the folder that holds
// the Workspace list (workspaces.yaml), so a cache cleaner never deletes a journal a --resume needs.
func Root() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the home folder for the Run journal: %w", err)
	}
	return filepath.Join(home, ".atlas", "runs"), nil
}

// Path is where the Run journal of a kind of run on the Workspace in wsDir is kept.
func Path(wsDir, kind string) (string, error) {
	root, err := Root()
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(wsDir)
	if err != nil {
		return "", err
	}
	// Symlinks are resolved so every spelling of the Map folder finds the same journal on --resume.
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("resolve the Map folder %s for the Run journal: %w", wsDir, err)
	}
	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(root, hex.EncodeToString(sum[:8]), kind+".json"), nil
}

// Read loads the journal saved at path.
func Read(path string) (*Journal, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var j Journal
	if err := json.Unmarshal(raw, &j); err != nil {
		return nil, fmt.Errorf("read Run journal %s: %w", path, err)
	}
	j.path = path
	return &j, nil
}

// Save replaces the journal file atomically; the folder and file are readable by their owner only.
func (j *Journal) Save() error {
	raw, err := json.Marshal(j)
	if err != nil {
		return err
	}
	return WriteFile(j.path, raw)
}

// WriteFile replaces the file at path with raw atomically (a temp file renamed over it), creating its folder;
// the folder and file are readable by their owner only.
func WriteFile(path string, raw []byte) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".journal-*")
	if err != nil {
		return err
	}
	committed, closed := false, false
	defer func() {
		if committed {
			return
		}
		var cleanup []error
		if !closed {
			if cerr := tmp.Close(); cerr != nil {
				cleanup = append(cleanup, fmt.Errorf("close temp journal: %w", cerr))
			}
		}
		if rerr := os.Remove(tmp.Name()); rerr != nil && !os.IsNotExist(rerr) {
			cleanup = append(cleanup, fmt.Errorf("remove temp journal: %w", rerr))
		}
		err = errors.Join(append([]error{err}, cleanup...)...)
	}()
	if err := tmp.Chmod(0o600); err != nil {
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		return err
	}
	closed = true
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	committed = true
	return nil
}

// Remove deletes the journal file; a journal already gone is not an error.
func (j *Journal) Remove() error {
	if err := os.Remove(j.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
