// Package gitrepo is the only code that touches git: it reads a default branch's tree at its tip commit.
package gitrepo

import (
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strings"

	"github.com/apoema/atlas/internal/domain"
)

type Repository struct {
	name          domain.RepositoryName
	dir, sha      string
	DefaultBranch string
	files         []string
	set           map[string]bool
}

func git(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

var envRe = regexp.MustCompile(`(^|/)\.env(\.|$)`)

// Open reads dir's default branch (origin/HEAD, else the current branch). It never lists .env files.
func Open(dir string, name domain.RepositoryName) (*Repository, error) {
	branch, err := git(dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	if err != nil {
		if branch, err = git(dir, "symbolic-ref", "--short", "HEAD"); err != nil {
			return nil, fmt.Errorf("%s: cannot determine default branch: %w", dir, err)
		}
	}
	sha, err := git(dir, "rev-parse", branch)
	if err != nil {
		return nil, fmt.Errorf("%s: cannot resolve %s: %w", dir, branch, err)
	}
	list, err := git(dir, "ls-tree", "-r", "--name-only", sha)
	if err != nil {
		return nil, err
	}
	r := &Repository{name: name, dir: dir, sha: sha, DefaultBranch: strings.TrimPrefix(branch, "origin/"), set: map[string]bool{}}
	for _, f := range strings.Split(list, "\n") {
		if f != "" && !envRe.MatchString(f) {
			r.files = append(r.files, f)
			r.set[f] = true
		}
	}
	sort.Strings(r.files)
	return r, nil
}

func (r *Repository) Name() domain.RepositoryName { return r.name }
func (r *Repository) SHA() string                 { return r.sha }
func (r *Repository) Files() []string             { return r.files }
func (r *Repository) Read(p string) ([]byte, bool) {
	if !r.set[p] {
		return nil, false
	}
	out, err := exec.Command("git", "-C", r.dir, "show", r.sha+":"+p).Output()
	return out, err == nil
}
