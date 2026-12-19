// Package gitrepo is the only code that touches git: it reads a default branch's tree at its tip commit.
package gitrepo

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/retry"
)

type Repository struct {
	name          domain.RepositoryName
	dir, sha      string
	head          string
	defaultBranch string
	files         []string
	set           map[string]bool

	// mu guards the cat-file process and the cache, so Reads from several goroutines take turns.
	mu     sync.Mutex
	batch  *catFile
	cache  map[string][]byte
	cached int
	// stopErr holds a failure to stop a process that Read dropped, for Close to report.
	stopErr error
}

// catFile is a running `git cat-file --batch`, started on the first Read and stopped by Close.
type catFile struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

// cacheBudget caps the bytes of file content one Repository keeps between Reads; files read past it are
// still served, just not remembered.
const cacheBudget = 64 << 20

func git(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return strings.TrimSpace(string(out)), busy(err)
}

// busy marks a git failure caused by another git process holding a lock, or by a transient IO error
// (see retry.TransientIO), as a Retryable failure; any other git failure stays as it is.
func busy(err error) error {
	if err == nil {
		return nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		stderr := string(exit.Stderr)
		if strings.Contains(stderr, ".lock': File exists") || strings.Contains(stderr, "Another git process") {
			return retry.Retryable(err)
		}
	}
	return retry.TransientIO(err)
}

var envRe = regexp.MustCompile(`(^|/)\.env(\.|rc$|$)`)

// Open reads dir's default branch: origin/HEAD, else a local main or master; never the current branch.
// It never lists .env files. exclude holds Repository-relative paths Atlas must not map; the view's
// SHA is the newest first-parent commit that changed anything else, so commits that only touched
// skipped paths (the Map's own folder, exclude entries) leave the recorded SHA — and the Map — still.
func Open(dir string, name domain.RepositoryName, exclude []string) (*Repository, error) {
	if !isTopLevel(dir) {
		return nil, fmt.Errorf("%s: %s is not the top level of a git repository", name, dir)
	}
	branch, err := git(dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	if err != nil {
		if retry.IsRetryable(err) {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		branch = ""
		for _, b := range []string{"main", "master"} {
			_, berr := git(dir, "rev-parse", "--verify", "-q", "refs/heads/"+b)
			if retry.IsRetryable(berr) {
				return nil, fmt.Errorf("%s: %w", name, berr)
			}
			if berr == nil {
				branch = b
				break
			}
		}
		if branch == "" {
			return nil, fmt.Errorf("%s: cannot determine default branch (no origin/HEAD, local main or master)", name)
		}
	}
	head, err := git(dir, "rev-parse", branch)
	if err != nil {
		return nil, fmt.Errorf("%s: cannot resolve %s: %w", dir, branch, err)
	}
	sha, err := scannedSHA(dir, head, exclude)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	list, err := git(dir, "ls-tree", "-r", "--name-only", sha)
	if err != nil {
		return nil, err
	}
	r := &Repository{name: name, dir: dir, sha: sha, head: head, defaultBranch: strings.TrimPrefix(branch, "origin/"), set: map[string]bool{}}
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

// Remote is the origin URL from git config, possibly with credentials; "" when there is none.
func (r *Repository) Remote() string {
	u, _ := git(r.dir, "config", "--get", "remote.origin.url")
	return u
}
func (r *Repository) Files() []string { return r.files }

// Read returns a file's content at the scanned SHA, or false for a path the view does not list (.env files
// included). Every Read goes through one `git cat-file --batch` process, and content is remembered until Close.
func (r *Repository) Read(p string) ([]byte, bool) {
	if !r.set[p] {
		return nil, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if b, ok := r.cache[p]; ok {
		return bytes.Clone(b), true
	}
	b, ok, err := r.fetch(p)
	if err != nil {
		// The stream may be out of step with its requests, so drop the process; the next Read starts a new one.
		// Read cannot return the stop error, so Close does.
		r.stopErr = errors.Join(r.stopErr, r.stop())
		return nil, false
	}
	if ok && r.cached+len(b) <= cacheBudget {
		if r.cache == nil {
			r.cache = map[string][]byte{}
		}
		r.cache[p] = b
		r.cached += len(b)
	}
	return bytes.Clone(b), ok
}

// fetch asks the cat-file process for one path, starting the process if none runs. A path that is missing
// or is not a file (a submodule) is ok == false; err is set only when the process or its output failed.
func (r *Repository) fetch(p string) (content []byte, ok bool, err error) {
	if r.batch == nil {
		cmd := exec.Command("git", "-C", r.dir, "cat-file", "--batch")
		in, err := cmd.StdinPipe()
		if err != nil {
			return nil, false, err
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, false, err
		}
		if err := cmd.Start(); err != nil {
			return nil, false, err
		}
		r.batch = &catFile{cmd: cmd, in: in, out: bufio.NewReader(out)}
	}
	if _, err := io.WriteString(r.batch.in, r.sha+":"+p+"\n"); err != nil {
		return nil, false, err
	}
	header, err := r.batch.out.ReadString('\n')
	if err != nil {
		return nil, false, err
	}
	header = strings.TrimSuffix(header, "\n")
	// Checked first: the echoed request holds the path, which may contain spaces.
	if strings.HasSuffix(header, " missing") {
		return nil, false, nil
	}
	f := strings.Fields(header)
	if len(f) != 3 {
		return nil, false, fmt.Errorf("cat-file: unexpected header %q", header)
	}
	size, err := strconv.Atoi(f[2])
	if err != nil || size < 0 {
		return nil, false, fmt.Errorf("cat-file: unexpected header %q", header)
	}
	body := make([]byte, size+1)
	if _, err := io.ReadFull(r.batch.out, body); err != nil {
		return nil, false, err
	}
	if body[size] != '\n' {
		return nil, false, fmt.Errorf("cat-file: %s: content does not end where its header said", p)
	}
	if f[1] != "blob" {
		return nil, false, nil
	}
	if size == 0 {
		return nil, true, nil // as `git show` gave for an empty file
	}
	return body[:size], true, nil
}

// Close stops the cat-file process, if one runs, and forgets the cached content. The view stays usable:
// Files, TreeHash and Commits do not need the process. A Read after Close starts a new process, which the
// caller must Close again. Close is safe to call more than once.
func (r *Repository) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cache, r.cached = nil, 0
	err := errors.Join(r.stopErr, r.stop())
	r.stopErr = nil
	return err
}

// stop ends the cat-file process and reaps it; the caller holds mu.
func (r *Repository) stop() error {
	if r.batch == nil {
		return nil
	}
	b := r.batch
	r.batch = nil
	return stopGit(b.cmd)
}

// Commits lists the default branch's commits with the paths each changed (a merge commit lists what it brought in over its first parent).
func (r *Repository) Commits() ([]domain.Commit, error) {
	out, err := exec.Command("git", "-C", r.dir, "log", "--diff-merges=first-parent", "--name-only", "--format=%x1e%H%x1f%B%x1f", r.head).Output()
	if err != nil {
		return nil, fmt.Errorf("%s: git log: %w", r.dir, busy(err))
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

// scannedSHA walks the default branch's first-parent commits newest first and returns the first
// one that changed a file Atlas maps. Commits that only touched skipped paths — .env files,
// spikes/examples/fixtures folders and exclude entries — cannot change the Map, so they must not
// move the recorded SHA. When no commit qualifies (every change was skipped), the oldest commit on
// the chain is returned: its mapped tree is the same empty one every later commit has.
func scannedSHA(dir, head string, exclude []string) (string, error) {
	skip := func(f string) bool { return envRe.MatchString(f) || ports.Skipped(f, exclude) }
	cmd := exec.Command("git", "-C", dir, "log", "--first-parent", "--diff-merges=first-parent", "--name-only", "--format=%x1e%H", head)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", busy(err)
	}
	if err := cmd.Start(); err != nil {
		return "", busy(err)
	}
	r := bufio.NewReader(stdout)
	last := head
	for {
		chunk, rerr := r.ReadBytes('\x1e')
		// Each record is "<sha>\n<blank><changed files>\n"; the leading \x1e of the stream yields an empty first chunk.
		if payload := strings.TrimSuffix(string(chunk), "\x1e"); payload != "" {
			lines := strings.Split(payload, "\n")
			sha := strings.TrimSpace(lines[0])
			mapped := false
			for _, f := range lines[1:] {
				if f != "" && !skip(f) {
					mapped = true
					break
				}
			}
			if mapped {
				if err := stopGit(cmd); err != nil {
					return "", fmt.Errorf("git log: %w", err)
				}
				return sha, nil
			}
			last = sha
		}
		if rerr != nil {
			if rerr != io.EOF {
				return "", errors.Join(fmt.Errorf("git log: %w", busy(rerr)), stopGit(cmd))
			}
			break
		}
	}
	if err := cmd.Wait(); err != nil {
		// Wait does not fill ExitError.Stderr as Output does, so busy needs it set.
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			exit.Stderr = stderr.Bytes()
		}
		return "", fmt.Errorf("git log: %w", busy(err))
	}
	return last, nil
}

// stopGit kills a git process whose output is no longer needed and reaps it. The exit status of a process
// that was just killed is expected and not an error; a failure to kill it, or to wait for it for any other
// reason, is returned.
func stopGit(cmd *exec.Cmd) error {
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("stop git: %w", err)
	}
	var exit *exec.ExitError
	if err := cmd.Wait(); err != nil && !errors.As(err, &exit) {
		return fmt.Errorf("wait for git: %w", err)
	}
	return nil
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
