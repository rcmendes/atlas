package gitrepo

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/rcmendes/atlas/internal/retry"
)

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commit(t *testing.T, dir, file, msg string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, file)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte(msg), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-q", "-m", msg)
}

func TestOpenDoesNotFallBackToCurrentBranch(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "feature")
	commit(t, dir, "a.txt", "init")
	if _, err := Open(dir, "acme/orders", nil); err == nil || !strings.Contains(err.Error(), "acme/orders") {
		t.Fatal("expected error naming the Repository, got", err)
	}
}

func TestOpenUsesLocalMainEvenWhenAnotherBranchIsCheckedOut(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	commit(t, dir, "a.txt", "init")
	run(t, dir, "checkout", "-q", "-b", "feature")
	commit(t, dir, "b.txt", "feat")
	r, err := Open(dir, "acme/orders", nil)
	if err != nil || r.DefaultBranch() != "main" || len(r.Files()) != 1 {
		t.Fatal(err, r)
	}
}

func TestOpenRejectsSubfolderOfAnotherRepository(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	commit(t, dir, "sub/a.txt", "init")
	if _, err := Open(filepath.Join(dir, "sub"), "acme/sub", nil); err == nil {
		t.Fatal("subfolder of another repository must not open")
	}
}

func TestOpenNeverListsEnvFiles(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	for _, f := range []string{".env", ".env.local", ".envrc", "app/.envrc", "keep.txt"} {
		commit(t, dir, f, f)
	}
	r, err := Open(dir, "acme/orders", nil)
	if err != nil || len(r.Files()) != 1 || r.Files()[0] != "keep.txt" {
		t.Fatal(err, r.Files())
	}
}

func TestOpenSHAIsNewestCommitTouchingMappedPaths(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	commit(t, dir, "a.txt", "init")
	init := run(t, dir, "rev-parse", "HEAD")
	commit(t, dir, "atlas/map.json", "map")
	commit(t, dir, "spikes/exp.txt", "spike")
	r, err := Open(dir, "acme/orders", []string{"atlas"})
	if err != nil || r.SHA() != init {
		t.Fatal(err, r.SHA(), init)
	}
	commit(t, dir, "b.txt", "code")
	r, err = Open(dir, "acme/orders", []string{"atlas"})
	if err != nil || r.SHA() != run(t, dir, "rev-parse", "HEAD") {
		t.Fatal(err, r.SHA())
	}
}

func TestCommitsAttributeFilesOfMergeCommits(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	commit(t, dir, "a.txt", "init")
	run(t, dir, "checkout", "-q", "-b", "f")
	commit(t, dir, "b.txt", "feat")
	run(t, dir, "checkout", "-q", "main")
	commit(t, dir, "c.txt", "other")
	run(t, dir, "merge", "-q", "--no-ff", "-m", "Merge REQ-9", "f")
	r, err := Open(dir, "acme/orders", nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := r.Commits()
	if err != nil {
		t.Fatal(err)
	}
	found, feat := false, false
	for _, c := range cs {
		if strings.HasPrefix(c.Message, "Merge REQ-9") {
			if len(c.Files) != 1 || c.Files[0] != "b.txt" {
				t.Fatal(c.Files)
			}
			found = true
		}
		if c.Message == "feat" || strings.HasPrefix(c.Message, "feat\n") {
			feat = true // branch commits stay listed too
		}
	}
	if !found || !feat {
		t.Fatal("merge or branch commit not listed", found, feat)
	}
}

func TestBusyMarksAGitLockRetryableAndNothingElse(t *testing.T) {
	lock := &exec.ExitError{Stderr: []byte("fatal: Unable to create '/r/.git/index.lock': File exists.\n\nAnother git process seems to be running")}
	if err := busy(lock); !retry.IsRetryable(err) {
		t.Errorf("busy(git lock) = %v, want a Retryable failure", err)
	}
	other := &exec.ExitError{Stderr: []byte("fatal: not a git repository")}
	if err := busy(other); retry.IsRetryable(err) {
		t.Errorf("busy(not a repository) = %v, want a permanent failure", err)
	}
	if busy(nil) != nil {
		t.Error("busy(nil) != nil, want nil")
	}
}

func TestBusyMarksTransientIOErrorsRetryableAndPermanentOnesNot(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		retryable bool
	}{
		{"EIO reading the repository", &os.PathError{Op: "read", Path: "/r/.git/HEAD", Err: syscall.EIO}, true},
		{"EAGAIN starting git", &exec.Error{Name: "git", Err: syscall.EAGAIN}, true},
		{"EBUSY wrapped", fmt.Errorf("git log: %w", syscall.EBUSY), true},
		{"unexpected EOF", io.ErrUnexpectedEOF, true},
		{"ENOENT", &os.PathError{Op: "open", Path: "/r", Err: syscall.ENOENT}, false},
		{"EACCES", &os.PathError{Op: "open", Path: "/r", Err: syscall.EACCES}, false},
		{"ENOSPC", syscall.ENOSPC, false},
		{"git not found", &exec.Error{Name: "git", Err: exec.ErrNotFound}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := retry.IsRetryable(busy(tc.err)); got != tc.retryable {
				t.Errorf("IsRetryable(busy(%v)) = %v, want %v", tc.err, got, tc.retryable)
			}
		})
	}
}

func TestOpenReportsATransientIOErrorOfScannedSHAAsRetryable(t *testing.T) {
	err := fmt.Errorf("git log: %w", busy(&os.PathError{Op: "read", Path: "pipe", Err: syscall.EIO}))
	if !retry.IsRetryable(err) {
		t.Errorf("a wrapped transient IO error lost its Retryable mark: %v", err)
	}
}
