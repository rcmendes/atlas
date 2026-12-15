package scan

import (
	"encoding/json"
	"fmt"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// scanJournal is the Run journal of one scan; the zero value (a nil pointer) keeps nothing.
type scanJournal struct{ j *runjournal.Journal }

// startJournal queues every Repository of the Workspace as a pending Work item and saves the journal.
func startJournal(wsDir string, repos []domain.RepositoryName, deps Deps) (*scanJournal, error) {
	if deps.JournalPath == nil {
		return &scanJournal{}, nil
	}
	path, err := deps.JournalPath(wsDir)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(repos))
	for i, r := range repos {
		names[i] = string(r)
	}
	j := runjournal.New(path, "scan", wsDir, names)
	if err := j.Save(); err != nil {
		return nil, fmt.Errorf("save Run journal: %w", err)
	}
	return &scanJournal{j: j}, nil
}

// record saves one Repository's outcome. A Repository that could not be opened is a failed Work item,
// recorded at once and not retried; an extraction error fails it too and is passed on by the caller.
func (s *scanJournal) record(name domain.RepositoryName, res RepositoryScan, extractErr error) error {
	if s.j == nil {
		return nil
	}
	for i := range s.j.Items {
		it := &s.j.Items[i]
		if it.Name != string(name) {
			continue
		}
		it.Attempts++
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
	if s.j == nil {
		return nil
	}
	return s.j.Remove()
}
