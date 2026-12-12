// Package maprepo is the Map repository use case: it initializes the Workspace folder as a
// git repository, publishes it to a remote only after an explicit yes, and commits scan output.
package maprepo

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// CreateGitHubRepo creates a remote repository and returns its clone URL; wired to the gh CLI
// by the composition root so tests never touch a hosting service.
type CreateGitHubRepo func(ownerName string) (cloneURL string, err error)

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// IsRepo reports whether dir is inside a git work tree.
func IsRepo(dir string) bool {
	_, err := git(dir, "rev-parse", "--is-inside-work-tree")
	return err == nil
}

func hasCommits(dir string) bool {
	_, err := git(dir, "rev-parse", "--verify", "-q", "HEAD")
	return err == nil
}

// CommitAll commits every change under dir and returns whether a commit was created.
// Commits carry a local identity so they never depend on the machine's git config.
func CommitAll(dir, message string) (bool, error) {
	if _, err := git(dir, "add", "-A"); err != nil {
		return false, err
	}
	if out, err := git(dir, "diff", "--cached", "--quiet"); err == nil && out == "" {
		return false, nil
	}
	_, err := git(dir, "-c", "user.name=atlas", "-c", "user.email=atlas@localhost", "commit", "-q", "-m", message)
	return err == nil, err
}

// EnsureRepo turns dir into a git repository with one initial commit when it is not one yet
// or has no commits; a repository with a history is returned unchanged.
func EnsureRepo(dir string) (initialized bool, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	if !IsRepo(dir) {
		if _, err := git(dir, "init", "-q", "-b", "main"); err != nil {
			return false, err
		}
		initialized = true
	}
	if !hasCommits(dir) {
		if _, err := git(dir, "add", "-A"); err != nil {
			return initialized, err
		}
		if _, err := git(dir, "-c", "user.name=atlas", "-c", "user.email=atlas@localhost", "commit", "-q", "--allow-empty", "-m", "Initial Map"); err != nil {
			return initialized, err
		}
	}
	return initialized, nil
}

// Push points origin at url and pushes the current branch, forcing nothing; the history the
// remote receives is the one already committed locally.
func Push(dir, url string) error {
	branch, err := git(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return err
	}
	existing := RemoteURL(dir)
	if existing != "" && existing != url {
		return fmt.Errorf("origin already points at %s; use git to move it before publishing elsewhere", existing)
	}
	if existing == "" {
		if _, err := git(dir, "remote", "add", "origin", url); err != nil {
			return err
		}
	}
	_, err = git(dir, "push", "-u", "origin", branch)
	return err
}

// RemoteURL returns the URL origin points at, or "" when there is no origin.
func RemoteURL(dir string) string {
	out, err := git(dir, "config", "--get", "remote.origin.url")
	if err != nil {
		return ""
	}
	return out
}

const scanTimeMarker = "scan time is this file's modification time\n"

// WriteLocalScanTime marks when a local-only Map was last scanned. The marker's content is
// constant so unchanged facts still produce no git diff; the file's modification time carries
// the timestamp. A Map with an origin remote uses commit freshness instead, so CI does not gain it.
func WriteLocalScanTime(dir, root string) error {
	if RemoteURL(dir) != "" {
		return nil
	}
	if err := os.WriteFile(filepath.Join(dir, scanRootFile), []byte(root+"\n"), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, ".atlas-scan"), []byte(scanTimeMarker), 0o644)
}

// scanRootFile records the --root of the last scan of a local-only Map, so doctor can check
// Repository clones without inferring it. A Map with a remote is shared, and a machine-local
// path does not belong in it.
const scanRootFile = ".atlas-scan-root"

// ReadScanRoot returns the scan root recorded by the last local-only scan, or "" when none.
func ReadScanRoot(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, scanRootFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ErrNoRepo is returned when committing scan output outside a git repository.
var ErrNoRepo = errors.New("the Map folder is not a git repository; run atlas setup again to make it one")

// CommitScanOutput commits the Map the scan just wrote when the Workspace folder is a git repository.
func CommitScanOutput(dir string) (bool, error) {
	if !IsRepo(dir) {
		return false, ErrNoRepo
	}
	return CommitAll(dir, "atlas scan: refresh the Map")
}

// HeadSHA reads the tip commit, for messages and tests.
func HeadSHA(dir string) string {
	out, err := git(dir, "rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	return out
}

// TopLevel returns the repository root dir belongs to.
func TopLevel(dir string) string {
	out, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return dir
	}
	return filepath.Clean(out)
}

// Sync clones url into dir, or fast-forwards an existing clone. shortcut: whole-repository
// clone; use a sparse checkout when a Map repository gets heavy.
func Sync(url, dir string) error {
	if IsRepo(dir) {
		_, err := git(dir, "pull", "-q", "--ff-only")
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	out, err := exec.Command("git", "clone", "-q", url, dir).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git clone %s: %w: %s", url, err, strings.TrimSpace(string(out)))
	}
	return nil
}
