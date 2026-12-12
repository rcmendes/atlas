package cli

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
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
Add a remote later with: atlas map init --remote <url>`

// mapInit turns the current folder into the Map repository.
func mapInit(args []string, stdin io.Reader, stdout io.Writer, log *slog.Logger) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	return mapInitIn(cwd, args, stdin, stdout, log)
}

func mapInitIn(wsAbs string, args []string, stdin io.Reader, stdout io.Writer, log *slog.Logger) error {
	fs := newFlagSet("map init")
	local := fs.Bool("local", false, "Keep the Map local: git history, no remote")
	remote := fs.String("remote", "", "Push the Map to this existing remote URL")
	github := fs.String("github", "", "Create the GitHub repository <owner>/<name> with gh and push")
	yes := fs.Bool("yes", false, "Skip the publish confirmation (the explicit yes, for scripts and CI)")
	if err := parseArgs(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return errUsage
	}
	modes := 0
	for _, on := range []bool{*local, *remote != "", *github != ""} {
		if on {
			modes++
		}
	}
	if modes != 1 {
		return fmt.Errorf("usage: atlas map init with exactly one of --local, --remote <url> or --github <owner>/<name>, run in the Map folder (atlas -C <dir> map init ...)")
	}
	url := *remote
	var err error
	if *github != "" {
		if !repoNameRe(*github) {
			return fmt.Errorf("invalid GitHub repository %q: use <owner>/<name>", *github)
		}
		if err := confirmPublish(stdin, stdout, "Create the private GitHub repository "+*github+" and publish the Map to it", *yes); err != nil {
			return err
		}
		if url, err = ghCreateRepo(*github); err != nil {
			return err
		}
	}
	if url != "" && *github == "" {
		// A git remote can also be a local folder, for example a shared filesystem.
		if _, err := domain.MapURLFrom(url); err != nil {
			if st, statErr := os.Stat(url); statErr != nil || !st.IsDir() {
				return err
			}
		}
		if err := confirmPublish(stdin, stdout, "Publish the Map to "+url, *yes); err != nil {
			return err
		}
	}
	initialized, err := maprepo.EnsureRepo(wsAbs)
	if err != nil {
		return err
	}
	if initialized {
		fmt.Fprintln(stdout, "initialized the Map repository in", wsAbs)
	}
	switch {
	case *local:
		fmt.Fprintln(stdout, localTradeOff)
		log.Info("map init completed", "workspace", wsAbs, "mode", "local")
		return nil
	default:
		if err := maprepo.Push(wsAbs, url); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "published the Map to", url)
		repointWorkspace(wsAbs, url, stdout, log)
		log.Info("map init completed", "workspace", wsAbs, "remote", url)
		return nil
	}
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
