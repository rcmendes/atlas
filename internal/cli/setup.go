package cli

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/apoema/atlas/internal/bootstrap"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/maprepo"
	"github.com/apoema/atlas/internal/scan"
)

// setup chains init, scan, map init and install for one folder of clones. Each step is the
// same code its own command runs, so every piece also works alone; setup only decides the
// defaults and asks about them. Re-running converges on the same result.
func setup(args []string, stdin io.Reader, stdout io.Writer, log *slog.Logger) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	nameArg := fs.String("name", "", "Workspace name (default: root folder name)")
	mapArg := fs.String("map", "", "publish the Map to this existing remote URL")
	local := fs.Bool("local", false, "keep the Map local, with no remote")
	harnessArg := fs.String("harness", "", "Harnesses to write, comma-separated; default: all found")
	yes := fs.Bool("yes", false, "take every default without asking")
	// The root is positional and may come before or after the flags.
	var root string
	for len(args) > 0 {
		if !strings.HasPrefix(args[0], "-") {
			if root != "" {
				return errUsage
			}
			root, args = args[0], args[1:]
			continue
		}
		if err := fs.Parse(args); err != nil {
			return errUsage
		}
		args = fs.Args()
	}
	if root == "" || (*local && *mapArg != "") {
		return errUsage
	}
	if *mapArg != "" {
		if _, err := domain.MapURLFrom(*mapArg); err != nil {
			return err
		}
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	name, err := domain.WorkspaceNameFrom(firstNonEmpty(*nameArg, filepath.Base(rootAbs)))
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	ws := domain.DefaultWorkspaceDir(home, name)
	in := bufio.NewReader(stdin)
	ask := func(prompt, def string) string {
		if *yes {
			return def
		}
		if def != "" {
			prompt += " [" + def + "]"
		}
		fmt.Fprint(stdout, prompt+": ")
		line, _ := in.ReadString('\n') // EOF takes the default, like Enter
		return firstNonEmpty(strings.TrimSpace(line), def)
	}

	d, err := bootstrap.Discover(rootAbs)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Found %d repositories under %s\n", len(d.Repositories), rootAbs)
	for _, r := range d.Repositories {
		fmt.Fprintln(stdout, "  -", r.Folder)
	}
	if len(d.InternalOrgs) != 0 {
		fmt.Fprintf(stdout, "Internal orgs: %s\n", strings.Join(d.InternalOrgs, ", "))
	}
	if !strings.EqualFold(ask("Write "+filepath.Join(ws, "workspace.yaml")+" from these? (y/n)", "y"), "y") {
		return errors.New("aborted: no files were written")
	}

	// workspace.yaml: the diff is shown by initWorkspace; a changed file is updated, not refused.
	initArgs := []string{"--root", rootAbs, "--workspace", ws}
	err = initWorkspace(initArgs, stdout)
	var exists bootstrap.ExistsError
	if errors.As(err, &exists) {
		err = initWorkspace(append(initArgs, "--force"), stdout)
	}
	if err != nil {
		return err
	}

	summary, scanErr := scan.RunWithSummary(rootAbs, ws, log, scanDeps())
	if scanErr != nil {
		return scanFailureError{err: scanErr, summary: summary}
	}

	// An existing remote is the default, so a re-run never silently turns a shared Map local.
	mapURL := firstNonEmpty(*mapArg, maprepo.RemoteURL(ws))
	if !*local && mapURL == "" {
		if a := ask("Map location: a remote git URL, or local", "local"); !strings.EqualFold(a, "local") {
			if _, err := domain.MapURLFrom(a); err != nil {
				return err
			}
			mapURL = a
		}
	}
	if *local && maprepo.RemoteURL(ws) != "" {
		return fmt.Errorf("the Map at %s already publishes to %s; drop --local, or move its origin with git first", ws, maprepo.RemoteURL(ws))
	}
	if *local {
		mapURL = ""
	}
	if maprepo.IsRepo(ws) {
		if _, err := maprepo.CommitScanOutput(ws); err != nil {
			return err
		}
	}
	mapArgs := []string{"--workspace", ws, "--local"}
	if mapURL != "" {
		mapArgs = []string{"--workspace", ws, "--remote", mapURL, "--yes"}
	}
	if err := mapInit(mapArgs, strings.NewReader(""), stdout, log); err != nil {
		return err
	}

	installArgs := []string{"--workspace", string(name), "--harness", ask("Harnesses to install into (claude,codex,devin; empty = every one found)", *harnessArg)}
	if mapURL != "" {
		installArgs = append(installArgs, "--map", mapURL)
	}
	if err := install(installArgs, stdout, log); err != nil {
		return err
	}
	where := "local only"
	if mapURL != "" {
		where = mapURL
	}
	fmt.Fprintf(stdout, "\nWorkspace %s: %s (Map: %s)\n", name, ws, where)
	renderScanSummary(stdout, summary)
	return nil
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}
