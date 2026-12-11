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

	"github.com/rcmendes/atlas/internal/bootstrap"
	"github.com/rcmendes/atlas/internal/config"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/maprepo"
	"github.com/rcmendes/atlas/internal/scan"
)

// setup chains init, scan, map init and install for one folder of clones. Each step is the
// same code its own command runs, so every piece also works alone; setup only decides the
// defaults and asks about them. Re-running converges on the same result.
func setup(args []string, stdin io.Reader, stdout io.Writer, log *slog.Logger) error {
	fs := newFlagSet("setup")
	nameArg := fs.String("name", "", "Workspace name (default: root folder name)")
	mapArg := fs.String("map", "", "publish the Map to this existing remote URL")
	local := fs.Bool("local", false, "keep the Map local, with no remote")
	harnessArg := fs.String("harness", "", "Harnesses to write, comma-separated; default: all found")
	yes := fs.Bool("yes", false, "take every default without asking")
	// The root is positional and may come before or after the flags.
	root, err := parseSetupRoot(fs, args)
	if err != nil {
		return err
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

	reg, err := readRegistry(home)
	if err != nil {
		return err
	}
	if top, ok := monoRepoRoot(rootAbs); ok {
		if *mapArg != "" || *local {
			return errors.New("--map and --local publish a dedicated Map; a single Repository keeps its in-Repository Map at .atlas, versioned and shared with the Repository itself")
		}
		return setupInRepository(home, reg, top, name, *harnessArg, ask, stdout, log)
	}
	// Checked before anything is written: a joined Map may already be cloned at ~/.atlas/<name>.
	legacy := domain.LegacyWorkspaceDir(home, name)
	if err := reg.claim(string(name), ws, legacy, maprepo.RemoteURL(ws), maprepo.RemoteURL(legacy)); err != nil {
		return err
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
	if !confirmed(ask("Write "+filepath.Join(ws, "workspace.yaml")+" from these? (y/n)", "y")) {
		return errors.New("aborted: no files were written")
	}

	if err := moveLegacyMapFolder(legacy, ws, stdout); err != nil {
		return err
	}
	if _, err := rehome(home, legacy, ws); err != nil { // an entry v0.16 `install --map <dir>` wrote
		return err
	}
	// A re-run merges into workspace.yaml, so hand edits survive; the diff is printed.
	result, err := bootstrap.Update(rootAbs, ws)
	if err := reportWrite(stdout, result, err); err != nil {
		return err
	}

	proposeRequirementPattern(rootAbs, ws, ask, stdout)

	entry := registryEntry{Name: string(name), Home: ws, Path: ".", Root: rootAbs}
	if u := maprepo.RemoteURL(ws); u != "" {
		entry.Home = remoteHome(u)
	}
	if err := listAndInstall(home, entry, ws, ask("Harnesses to install into (claude,codex,devin; empty = every one found)", *harnessArg), stdout, log); err != nil {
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
	// Publishing repoints the Workspace list entry (see repointWorkspace).
	if err := mapInit(mapArgs, strings.NewReader(""), stdout, log); err != nil {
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

// parseSetupRoot consumes the interleaved positional root and flags. Go's flag package
// stops at the first positional argument, so each parse is followed by another pass until
// every trailing flag has been consumed.
func parseSetupRoot(fs *flag.FlagSet, args []string) (string, error) {
	var root string
	for len(args) > 0 {
		if !strings.HasPrefix(args[0], "-") {
			if root != "" {
				return "", errUsage
			}
			root, args = args[0], args[1:]
			continue
		}
		if err := parseArgs(fs, args); err != nil {
			return "", err
		}
		args = fs.Args()
	}
	return root, nil
}

// monoRepoRoot reports whether root is inside one git work tree rather than a folder of
// sibling clones, and returns the work tree's top-level folder. A folder below the top-level
// still counts as a folder of clones when it directly holds clones (for example ~/code under
// a dotfiles home repository); otherwise the containing Repository is the mono-repo root.
func monoRepoRoot(rootAbs string) (top string, ok bool) {
	top, err := scanGit(rootAbs, "rev-parse", "--show-toplevel")
	if err != nil || top == "" {
		return "", false
	}
	if sameFolder(top, rootAbs) {
		return top, true
	}
	d, derr := bootstrap.Discover(rootAbs)
	if derr == nil && len(d.Repositories) != 0 {
		return "", false
	}
	return top, true
}

// sameFolder compares two paths the way git does, through symlinks.
func sameFolder(a, b string) bool {
	clean := func(p string) string {
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			p = resolved
		}
		return filepath.Clean(p)
	}
	return clean(a) == clean(b)
}

// setupInRepository is the mono-repo flow: the Map lives at <top>/.atlas inside the one
// Repository at top, so there is no dedicated Workspace folder, no Map repository to init
// and nothing to publish — the Map is versioned and shared with the Repository itself.
// The scan uses the same root inference as atlas scan without --root, and the installed
// skill is the Workspace-agnostic one that finds .atlas from the checkout.
func setupInRepository(home string, reg registry, top string, name domain.WorkspaceName, harnessArg string, ask func(prompt, def string) string, stdout io.Writer, log *slog.Logger) error {
	ws := filepath.Join(top, ".atlas")
	d, err := bootstrap.DiscoverRepository(top)
	if err != nil {
		return err
	}
	origin := d.Repositories[0].Remote
	if err := reg.claim(string(name), origin); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%s is one git Repository (%s); the in-Repository Map lives at %s\n", top, d.Repositories[0].Remote, ws)
	if !confirmed(ask("Write "+filepath.Join(ws, "workspace.yaml")+" for this Repository? (y/n)", "y")) {
		return errors.New("aborted: no files were written")
	}

	result, err := bootstrap.UpdateRepository(top, ws)
	if err := reportWrite(stdout, result, err); err != nil {
		return err
	}

	scanRoot, err := inferScanRoot(ws)
	if err != nil {
		return err
	}
	proposeRequirementPattern(scanRoot, ws, ask, stdout)
	entry := registryEntry{Name: string(name), Home: origin, Path: ".atlas", Root: scanRoot}
	if err := listAndInstall(home, entry, ws, ask("Harnesses to install into (claude,codex,devin; empty = every one found)", harnessArg), stdout, log); err != nil {
		return err
	}
	summary, scanErr := scan.RunWithSummary(scanRoot, ws, log, scanDeps())
	if scanErr != nil {
		return scanFailureError{err: scanErr, summary: summary}
	}
	fmt.Fprintf(stdout, "\nWorkspace %s: %s (in-Repository Map, versioned with the Repository; commit it yourself)\n", name, ws)
	renderScanSummary(stdout, summary)
	return nil
}

// listAndInstall records the Workspace in the Workspace list and installs the skill. Setup
// runs it before the scan, so a scan that stops (for example on a missing clone) still leaves
// the Workspace reachable and no v0.16 skill pointing at a Map folder that has moved.
func listAndInstall(home string, e registryEntry, ws, harnesses string, stdout io.Writer, log *slog.Logger) error {
	if err := recordWorkspace(home, e, ws, ws); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "listed", e.Name, "in", registryFile(home))
	return installOrNote([]string{"--harness", harnesses}, stdout, log)
}

// moveLegacyMapFolder moves a v0.16 Map folder from ~/.atlas/<name>/<name> up to
// ~/.atlas/<name>, keeping its git history, before setup writes there. It refuses when the
// parent holds anything else, so nothing is overwritten or swallowed by the new repository.
func moveLegacyMapFolder(legacy, ws string, stdout io.Writer) error {
	if _, err := os.Stat(filepath.Join(legacy, "workspace.yaml")); err != nil {
		return nil
	}
	entries, err := os.ReadDir(ws)
	if err != nil {
		return err
	}
	if len(entries) != 1 {
		return fmt.Errorf("cannot move the Map from %s up to %s: %s holds other files; move or remove them, then run setup again", legacy, ws, ws)
	}
	tmp := ws + ".moving"
	if err := os.Rename(legacy, tmp); err != nil {
		return err
	}
	if err := os.Remove(ws); err != nil {
		return err
	}
	if err := os.Rename(tmp, ws); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "moved the Map from %s to %s\n", legacy, ws)
	return nil
}

// confirmed reads a y/n answer: y or yes in any case.
func confirmed(answer string) bool {
	a := strings.ToLower(strings.TrimSpace(answer))
	return a == "y" || a == "yes"
}

// proposeRequirementPattern offers the Requirement ID pattern found in the clones' history
// when workspace.yaml sets none, and writes it on a yes.
func proposeRequirementPattern(root, ws string, ask func(prompt, def string) string, stdout io.Writer) {
	cfg, err := config.Load(ws)
	if err != nil || cfg.RequirementPattern != nil {
		return
	}
	p, ok := detectRequirementPattern(root, cfg.Repositories)
	if !ok {
		return
	}
	fmt.Fprintln(stdout, "Detected "+describeProposal(p))
	if confirmed(ask("Add it to "+filepath.Join(ws, "workspace.yaml")+"? (y/n)", "y")) {
		if err := writeRequirementPattern(ws, p.Pattern); err != nil {
			fmt.Fprintln(stdout, "not written:", err)
		}
	}
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// installOrNote runs install but, when no harness exists yet, reports the next step instead of failing
// after the Workspace and Map are already written.
func installOrNote(args []string, stdout io.Writer, log *slog.Logger) error {
	err := install(args, stdout, log)
	if errors.As(err, new(errNoHarness)) {
		fmt.Fprintln(stdout, "no supported harness found; install the skill later with: atlas install --harness claude (or codex, devin)")
		return nil
	}
	return err
}
