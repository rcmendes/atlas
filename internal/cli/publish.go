package cli

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/maprepo"
)

// ghCreateRepo is a variable so tests can fake GitHub; the real one uses the gh CLI and
// creates a private repository, since the Map names Repositories and Units.
var ghCreateRepo = func(ownerName string) (string, error) {
	out, err := exec.Command("gh", "repo", "create", ownerName, "--private").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("gh repo create: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return "https://github.com/" + ownerName + ".git", nil
}

var repoNameRe = func(ownerName string) bool {
	parts := strings.Split(ownerName, "/")
	if len(parts) != 2 {
		return false
	}
	for _, p := range parts {
		if p == "" || strings.ContainsAny(p, " \t\n\"'`$\\") {
			return false
		}
	}
	return true
}

// confirmPublish asks for an explicit yes on stdin; --yes is the scripted equivalent.
// Anything else aborts the publish: the Map names Repositories and Units and may be private.
func confirmPublish(stdin io.Reader, stdout io.Writer, action string, assumeYes bool) error {
	if assumeYes {
		return nil
	}
	fmt.Fprintf(stdout, "%s. Type yes to continue: ", action)
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && line == "" {
		return fmt.Errorf("publishing requires an explicit yes")
	}
	if strings.ToLower(strings.TrimSpace(line)) != "yes" {
		return fmt.Errorf("aborted: publishing requires an explicit yes")
	}
	return nil
}

const localTradeOff = `Local-only Map: no sharing with the team, no CI refresh, not available on other machines.
The folder is still a git repository, so changes stay reviewable and atlas scan --commit works.
Publish it later with: atlas publish <url>`

// publish implements `atlas publish [<workspace>] (<url> | --github <owner>/<name>) [--yes]`.
// With --github the one positional is the Workspace; otherwise the last one is the remote.
func publish(args []string, stdin io.Reader, stdout io.Writer, log *slog.Logger) error {
	fs := newFlagSet("publish")
	github := fs.String("github", "", "create the private GitHub repository <owner>/<name> with gh and push to it")
	yes := fs.Bool("yes", false, "skip the publish confirmation (the explicit yes, for scripts and CI)")
	pos, err := parsePositionals(fs, args, 2)
	if err != nil {
		return err
	}
	var name, url string
	switch {
	case *github != "" && len(pos) == 0:
	case *github != "" && len(pos) == 1:
		name = pos[0]
	case *github == "" && len(pos) == 2:
		name, url = pos[0], pos[1]
	case *github == "" && len(pos) == 1:
		url = pos[0]
	default:
		return fmt.Errorf("usage: atlas publish [<workspace>] (<url> | --github <owner>/<name>) [--yes]")
	}
	ws, err := resolveWorkspace(name)
	if err != nil {
		return err
	}
	return publishMap(ws, url, *github, *yes, stdin, stdout, log)
}

// publishMap makes the Map folder ws a git repository and pushes it to url, or to the GitHub
// repository github it creates, after an explicit yes. Everything that can refuse is checked
// before the prompt, so a refusal never leaves a created repository behind.
func publishMap(ws, url, github string, yes bool, stdin io.Reader, stdout io.Writer, log *slog.Logger) error {
	// An In-Repository Map shares the host Repository's git: pushing there would publish the product.
	if top, err := scanGit(ws, "rev-parse", "--show-toplevel"); err == nil && sameFolder(filepath.Join(top, ".atlas"), ws) {
		return fmt.Errorf("%s is an In-Repository Map: it is versioned and shared with the Repository at %s, so there is nothing to publish", ws, top)
	}
	existing := maprepo.RemoteURL(ws)
	if github != "" {
		if !repoNameRe(github) {
			return fmt.Errorf("invalid GitHub repository %q: use <owner>/<name>", github)
		}
		if existing != "" {
			return fmt.Errorf("the Map at %s already publishes to %s; use git to move its origin before publishing elsewhere", ws, existing)
		}
	} else {
		// A git remote can also be a local folder, for example a shared filesystem.
		if _, err := domain.MapURLFrom(url); err != nil {
			st, statErr := os.Stat(url)
			if statErr != nil || !st.IsDir() {
				return err
			}
			if url, err = filepath.Abs(url); err != nil {
				return err
			}
		}
		if existing != "" && existing != url {
			return fmt.Errorf("the Map at %s already publishes to %s; use git to move its origin before publishing elsewhere", ws, existing)
		}
	}
	if github != "" {
		if err := confirmPublish(stdin, stdout, "Create the private GitHub repository "+github+" and publish the Map to it", yes); err != nil {
			return err
		}
		var err error
		if url, err = ghCreateRepo(github); err != nil {
			return err
		}
	} else if err := confirmPublish(stdin, stdout, "Publish the Map to "+url, yes); err != nil {
		return err
	}
	if err := ensureMapRepo(ws, stdout); err != nil {
		return err
	}
	if err := maprepo.Push(ws, url); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "published the Map to", url)
	repointWorkspace(ws, url, stdout, log)
	log.Info("publish completed", "workspace", ws, "remote", url)
	return nil
}

// ensureMapRepo makes the Map folder ws a git repository with its contents committed.
func ensureMapRepo(ws string, stdout io.Writer) error {
	initialized, err := maprepo.EnsureRepo(ws)
	if initialized {
		fmt.Fprintln(stdout, "initialized the Map repository in", ws)
	}
	return err
}

// repointWorkspace points the Workspace list entry of the Map folder ws at the remote it was
// just published to, so the skill clones and pulls it from there. A Map folder no entry
// lists (published before setup ever ran) is left for setup to record.
func repointWorkspace(ws, url string, stdout io.Writer, log *slog.Logger) {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Warn("cannot update the Workspace list: no home folder", "error", err)
		return
	}
	changed, err := rehome(home, ws, remoteHome(url))
	if err != nil {
		log.Warn("cannot update the Workspace list", "error", err)
		return
	}
	if changed {
		fmt.Fprintln(stdout, "updated", registryFile(home))
	}
}
