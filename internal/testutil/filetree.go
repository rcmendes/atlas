// Package testutil holds helpers shared by tests across packages.
package testutil

import (
	"sort"

	"github.com/rcmendes/atlas/internal/domain"
)

// FileTree is an in-memory ports.RepositoryView for tests: path to content.
type FileTree struct {
	Repo domain.RepositoryName
	Rev  string
	Tree map[string]string
}

func (t FileTree) Name() domain.RepositoryName { return t.Repo }
func (t FileTree) SHA() string                 { return t.Rev }
func (t FileTree) DefaultBranch() string       { return "main" }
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
