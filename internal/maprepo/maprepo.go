// Package maprepo is the Map repository use case: it initializes the Workspace folder as a
// git repository, publishes it to a remote only after an explicit yes, and commits scan output.
package maprepo

import (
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

// identity returns git flags for a fallback author when dir's git config names none, so a
// commit never fails on a machine without one while a configured identity (CI's bot, the user) wins.
func identity(dir string) []string {
	name, _ := git(dir, "config", "user.name")
	email, _ := git(dir, "config", "user.email")
	if name != "" && email != "" {
		return nil
	}
	return []string{"-c", "user.name=atlas", "-c", "user.email=atlas@localhost"}
}

func commit(dir string, args ...string) (string, error) {
	return git(dir, append(identity(dir), append([]string{"commit", "-q"}, args...)...)...)
}

// CommitAll commits every change under dir and returns whether a commit was created.
func CommitAll(dir, message string) (bool, error) {
	if _, err := git(dir, "add", "-A"); err != nil {
		return false, err
	}
	if out, err := git(dir, "diff", "--cached", "--quiet"); err == nil && out == "" {
		return false, nil
	}
	_, err := commit(dir, "-m", message)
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
		if _, err := commit(dir, "--allow-empty", "-m", "Initial Map"); err != nil {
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

// IsDedicated reports whether dir is the root of its own git repository: a dedicated Map
// repository, which holds nothing but the Map. An In-Repository Map's folder, or a folder inside
// some other repository (a dotfiles home), is not.
func IsDedicated(dir string) bool {
	return IsRepo(dir) && sameDir(TopLevel(dir), dir)
}

func sameDir(a, b string) bool {
	clean := func(p string) string {
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			p = resolved
		}
		return filepath.Clean(p)
	}
	return clean(a) == clean(b)
}

// CommitDedicated commits everything in a dedicated Map repository and reports whether a commit
// was made. Any other folder is left alone: Atlas never commits into a repository it does not own.
func CommitDedicated(dir, message string) (bool, error) {
	if !IsDedicated(dir) {
		return false, nil
	}
	return CommitAll(dir, message)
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

// Sync clones url into dir, or fast-forwards an existing clone, with git limited and non-interactive as in Clone.
// shortcut: whole-repository clone; use a sparse checkout when a Map repository gets heavy.
func Sync(url, dir string) error {
	if IsRepo(dir) {
		cmd := exec.Command("git", "-C", dir, "pull", "-q", "--ff-only")
		cmd.Env = GitEnv(dir)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("git pull failed (%v); run git pull in %s to see why", err, dir)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	return Clone(url, dir)
}

// Clone clones the Repository at url into dir, which must not exist. url comes from a shared workspace.yaml, so
// git may use only the https, ssh and file transports (never ext:: and the like, whatever git's own config
// allows), and `--` keeps url from being read as an option. Authentication is left to git's own configuration.
func Clone(url, dir string) error {
	cmd := exec.Command("git", "clone", "-q", "--", url, dir)
	cmd.Env = GitEnv("")
	// git's own message can carry the URL with its credentials or a token in its query, so only the exit status is
	// kept, as sync does for fetch.
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git clone failed (%v); run git clone yourself to see why", err)
	}
	return nil
}

// GitEnv is the environment of a git process that may reach a remote, run in the repository dir ("" for none). git
// may use only the https, ssh and file transports, whatever git's own config allows. When no one can answer a prompt
// (stdin is not a terminal, or CI is set), git never waits on one: GIT_TERMINAL_PROMPT=0 stops credential prompts,
// and ssh runs with BatchMode=yes, so a remote that needs credentials git cannot find fails at once. At a terminal
// outside CI git keeps its prompts. An ssh the user chose (GIT_SSH_COMMAND, GIT_SSH or core.sshCommand) is kept as is.
func GitEnv(dir string) []string {
	env := append(os.Environ(), "GIT_ALLOW_PROTOCOL=https:ssh:file")
	if StdinIsTerminal() && os.Getenv("CI") == "" {
		return env
	}
	env = append(env, "GIT_TERMINAL_PROMPT=0")
	if os.Getenv("GIT_SSH_COMMAND") != "" || os.Getenv("GIT_SSH") != "" {
		return env
	}
	args := []string{"config", "--get", "core.sshCommand"}
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	// Exit 1 means core.sshCommand is unset; any other failure also leaves it to the default ssh.
	if out, err := exec.Command("git", args...).Output(); err == nil && strings.TrimSpace(string(out)) != "" {
		return env
	}
	return append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
}

// StdinIsTerminal reports whether stdin is a terminal, where someone can answer git's prompts. It is a variable so
// tests can choose the answer.
var StdinIsTerminal = func() bool {
	st, err := os.Stdin.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}
