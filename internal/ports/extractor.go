package ports

import (
	"sort"

	"github.com/apoema/atlas/internal/domain"
)

// RepositoryView is a read-only view of a Repository's default branch at one commit.
type RepositoryView interface {
	Name() domain.RepositoryName
	SHA() string
	// Files lists every file path, sorted, slash-separated.
	Files() []string
	// Read returns a file's content, or false when it does not exist.
	Read(path string) ([]byte, bool)
}

type Stage int

// Stages run in this order; each reads the facts of the earlier ones.
const (
	Structure Stage = iota
	Surface
	Deployment
)

// Extractor turns one ecosystem's files into facts. prior holds the facts of earlier stages.
type Extractor interface {
	Name() string
	Stage() Stage
	Extract(view RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error)
}

// FileTree is an in-memory RepositoryView for tests: path to content.
type FileTree struct {
	Repo domain.RepositoryName
	Rev  string
	Tree map[string]string
}

func (t FileTree) Name() domain.RepositoryName { return t.Repo }
func (t FileTree) SHA() string                 { return t.Rev }
func (t FileTree) Files() []string {
	out := make([]string, 0, len(t.Tree))
	for p := range t.Tree {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}
func (t FileTree) Read(p string) ([]byte, bool) {
	s, ok := t.Tree[p]
	return []byte(s), ok
}

// CommitHistory is implemented by views that can list default-branch commits (newest first).
type CommitHistory interface {
	Commits() ([]domain.Commit, error)
}
