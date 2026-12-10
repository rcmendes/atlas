package cli

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rcmendes/atlas/internal/adapters/harness"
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

func mapInit(args []string, stdin io.Reader, stdout io.Writer, log *slog.Logger) error {
	fs := flag.NewFlagSet("map init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	ws := fs.String("workspace", ".", "Workspace folder that becomes the Map repository")
	local := fs.Bool("local", false, "Keep the Map local: git history, no remote")
	remote := fs.String("remote", "", "Push the Map to this existing remote URL")
	github := fs.String("github", "", "Create the GitHub repository <owner>/<name> with gh and push")
	yes := fs.Bool("yes", false, "Skip the publish confirmation (the explicit yes, for scripts and CI)")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return errUsage
	}
	modes := 0
	for _, on := range []bool{*local, *remote != "", *github != ""} {
		if on {
			modes++
		}
	}
	if modes != 1 {
		return fmt.Errorf("usage: atlas map init --workspace <dir> with exactly one of --local, --remote <url> or --github <owner>/<name>")
	}
	wsAbs, err := filepath.Abs(*ws)
	if err != nil {
		return err
	}
	url := *remote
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
		updateSkillConfig(wsAbs, url, stdout, log)
		log.Info("map init completed", "workspace", wsAbs, "remote", url)
		return nil
	}
}

// updateSkillConfig rewrites the atlas skill of every harness that already has it so its
// Config points at the remote the Map was just published to; the Workspace name is read
// back from the installed skill so re-running never renames it.
func updateSkillConfig(ws, url string, stdout io.Writer, log *slog.Logger) {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Warn("cannot update the skill config: no home folder", "error", err)
		return
	}
	written, err := harness.Rewire(home, domain.MapURL(url))
	if err != nil {
		log.Warn("cannot update the skill config", "error", err)
		return
	}
	for _, f := range written {
		fmt.Fprintln(stdout, "updated", f)
	}
}
