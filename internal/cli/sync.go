package cli

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/maprepo"
	"github.com/rcmendes/atlas/internal/scan"
)

// syncClones implements `atlas sync [<workspace>] [--root <dir>] [--profile <name>]`: everything `atlas clone` does,
// then a fast-forward of the current branch of each Core Repository already cloned (ADR-0019).
func syncClones(args []string, stdout io.Writer, log *slog.Logger) error {
	root, urls, err := cloneSetup("sync", args, stdout)
	if err != nil {
		return err
	}
	// The clones there before this run are the ones to fast-forward; the ones cloned now are already current.
	existing, err := listClones(root)
	if err != nil {
		return err
	}
	cloneErr := cloneMissing("sync", root, urls, log)
	return errors.Join(cloneErr, fastForwardAll(root, existing, urls, log))
}

// fastForwardAll fast-forwards each of clones whose origin is one of urls, logging one line per clone. Other
// clones are left alone. A failure is named and the rest go on; any failure makes the returned error.
func fastForwardAll(root string, clones []scan.Clone, urls []string, log *slog.Logger) error {
	listed := map[string]domain.RepositoryName{}
	for _, url := range urls {
		if n, err := domain.RepositoryNameOfRemote(strings.TrimSpace(url)); err == nil {
			listed[domain.RemoteIdentity(url)] = n
		}
	}
	var failed []string
	for _, c := range clones {
		n, ok := listed[domain.RemoteIdentity(c.Origin)]
		if c.Origin == "" || !ok {
			continue
		}
		result, skipped, err := fastForward(filepath.Join(root, c.Folder))
		switch {
		case err != nil:
			log.Error("sync", "repository", n, "folder", c.Folder, "result", "failed", "reason", err.Error())
			failed = append(failed, string(n)+" ("+err.Error()+")")
		case skipped != "":
			log.Warn("sync", "repository", n, "folder", c.Folder, "result", "skipped", "reason", skipped)
		default:
			log.Info("sync", "repository", n, "folder", c.Folder, "result", result)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("atlas sync: %d clones failed to fast-forward: %s", len(failed), strings.Join(failed, "; "))
	}
	return nil
}

// fastForward fetches the clone in dir and fast-forwards its current branch to its upstream, returning what it did,
// or why it skipped the clone without touching its files: a detached HEAD, no upstream, uncommitted changes or
// untracked files, or a branch that has diverged from its upstream. It never switches branches.
func fastForward(dir string) (result, skipped string, err error) {
	_, err = syncGit(dir, "symbolic-ref", "-q", "HEAD")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", "detached HEAD", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("git symbolic-ref HEAD failed (%v)", err)
	}
	if _, err := syncGit(dir, "rev-parse", "--abbrev-ref", "@{upstream}"); err != nil {
		return "", "the current branch has no upstream", nil
	}
	status, err := syncGit(dir, "status", "--porcelain")
	if err != nil {
		return "", "", fmt.Errorf("git status failed (%v)", err)
	}
	if status != "" {
		return "", "uncommitted changes or untracked files", nil
	}
	if _, err := syncGit(dir, "fetch", "-q"); err != nil {
		// git's own message can carry the remote URL with its credentials, so only the exit status is kept.
		return "", "", fmt.Errorf("git fetch failed (%v); run git fetch in %s to see why", err, dir)
	}
	current, err := isAncestor(dir, "@{upstream}", "HEAD")
	if err != nil {
		return "", "", err
	}
	if current {
		return "up to date", "", nil
	}
	behind, err := isAncestor(dir, "HEAD", "@{upstream}")
	if err != nil {
		return "", "", err
	}
	if !behind {
		return "", "the current branch has diverged from its upstream", nil
	}
	if _, err := syncGit(dir, "merge", "-q", "--ff-only", "@{upstream}"); err != nil {
		return "", "", fmt.Errorf("git merge --ff-only failed (%v)", err)
	}
	return "fast-forwarded", "", nil
}

// isAncestor reports whether commit a is an ancestor of (or the same as) commit b in dir.
func isAncestor(dir, a, b string) (bool, error) {
	_, err := syncGit(dir, "merge-base", "--is-ancestor", a, b)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("git merge-base %s %s failed (%v)", a, b, err)
	}
	return true, nil
}

// syncGit runs git in dir and returns its trimmed stdout. Like maprepo.Clone it runs with maprepo.GitEnv, so git
// uses only the https, ssh and file transports and never waits on a prompt, and it takes no optional locks, so a
// read leaves .git untouched.
func syncGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir, "--no-optional-locks"}, args...)...)
	cmd.Env = maprepo.GitEnv(dir)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}
