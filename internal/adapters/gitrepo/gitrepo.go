// Package gitrepo is the only code that touches git: it reads a default branch's tree at its tip commit.
package gitrepo

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/apoema/atlas/internal/domain"
)

type Repository struct {
	name          domain.RepositoryName
	dir, sha      string
	defaultBranch string
	files         []string
	set           map[string]bool
}

func git(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

var envRe = regexp.MustCompile(`(^|/)\.env(\.|rc$|$)`)

// Open reads dir's default branch: origin/HEAD, else a local main or master; never the current branch.
// It never lists .env files.
func Open(dir string, name domain.RepositoryName) (*Repository, error) {
	if !isTopLevel(dir) {
		return nil, fmt.Errorf("%s: %s is not the top level of a git repository", name, dir)
	}
	branch, err := git(dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	if err != nil {
		branch = ""
		for _, b := range []string{"main", "master"} {
			if _, err := git(dir, "rev-parse", "--verify", "-q", "refs/heads/"+b); err == nil {
				branch = b
				break
			}
		}
		if branch == "" {
			return nil, fmt.Errorf("%s: cannot determine default branch (no origin/HEAD, local main or master)", name)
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
	r := &Repository{name: name, dir: dir, sha: sha, defaultBranch: strings.TrimPrefix(branch, "origin/"), set: map[string]bool{}}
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
func (r *Repository) DefaultBranch() string       { return r.defaultBranch }
func (r *Repository) Files() []string             { return r.files }
func (r *Repository) Read(p string) ([]byte, bool) {
	if !r.set[p] {
		return nil, false
	}
	out, err := exec.Command("git", "-C", r.dir, "show", r.sha+":"+p).Output()
	return out, err == nil
}

// Commits lists the default branch's commits with the paths each changed (a merge commit lists what it brought in over its first parent).
func (r *Repository) Commits() ([]domain.Commit, error) {
	out, err := exec.Command("git", "-C", r.dir, "log", "--diff-merges=first-parent", "--name-only", "--format=%x1e%H%x1f%B%x1f", r.sha).Output()
	if err != nil {
		return nil, fmt.Errorf("%s: git log: %w", r.dir, err)
	}
	var cs []domain.Commit
	for _, rec := range strings.Split(string(out), "\x1e")[1:] {
		p := strings.SplitN(rec, "\x1f", 3)
		if len(p) < 3 {
			continue
		}
		c := domain.Commit{SHA: p[0], Message: p[1]}
		for _, f := range strings.Split(p[2], "\n") {
			if f != "" {
				c.Files = append(c.Files, f)
			}
		}
		cs = append(cs, c)
	}
	return cs, nil
}

// TreeHash is the git tree id of the folder at path in the scanned commit; it changes when any file under it changes.
func (r *Repository) TreeHash(path string) string {
	rev := r.sha + "^{tree}"
	if path != "" {
		rev = r.sha + ":" + path
	}
	h, _ := git(r.dir, "rev-parse", rev)
	return h
}

// isTopLevel guards against a plain folder that sits inside some other git repository.
func isTopLevel(dir string) bool {
	top, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return false
	}
	a, err1 := filepath.EvalSymlinks(top)
	b, err2 := filepath.EvalSymlinks(dir)
	return err1 == nil && err2 == nil && a == b
}
