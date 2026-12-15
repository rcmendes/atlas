// Package runjournal keeps the Run journal of a scan on the machine, outside the Map: its Work items
// with their statuses and failures, and the results of those already finished.
package runjournal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Status is where a Work item stands.
type Status string

const (
	// Pending is a Work item not yet processed.
	Pending Status = "pending"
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
}

// Journal is the Run journal of one run. It holds no API key, only Work items and their results.
type Journal struct {
	Kind      string `json:"kind"`
	Workspace string `json:"workspace"`
	Items     []Item `json:"items"`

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

// Root is the folder holding the Run journals of this machine's user, under the user cache folder.
func Root() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find the user cache folder for the Run journal: %w", err)
	}
	return filepath.Join(cache, "atlas", "runs"), nil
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
	dir := filepath.Dir(j.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".journal-*")
	if err != nil {
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), j.path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// Remove deletes the journal file; a journal already gone is not an error.
func (j *Journal) Remove() error {
	if err := os.Remove(j.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
