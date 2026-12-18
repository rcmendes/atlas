package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/rcmendes/atlas/internal/adapters/harness"
	"github.com/rcmendes/atlas/internal/bootstrap"
	"github.com/rcmendes/atlas/internal/config"
	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/maprepo"
	"github.com/rcmendes/atlas/internal/scan"
)

// errSetupPublishFlags answers --map and --local, removed by ATLAS-78, with one line.
var errSetupPublishFlags = errors.New("setup no longer takes --map or --local: it always keeps the Map local; publish it afterwards with atlas publish <workspace> <url>")

// setup shows one plan for a folder of clones (or one Repository), asks once, then writes
// workspace.yaml, lists the Workspace, installs the skill, scans, and makes the Map folder a
// local git repository. Re-running converges on the same result.
// setupScan makes setup's scan start over, as it always has: setup has no --resume to offer.
var setupScan = scan.Options{Fresh: true}

func setup(args []string, stdin io.Reader, stdout io.Writer, log *slog.Logger) error {
	for _, a := range args {
		for _, f := range []string{"map", "local"} {
			if a == "-"+f || a == "--"+f || strings.HasPrefix(a, "-"+f+"=") || strings.HasPrefix(a, "--"+f+"=") {
				return errSetupPublishFlags
			}
		}
	}
	fs := newFlagSet("setup")
	nameArg := fs.String("name", "", "Workspace name (default: root folder name)")
	harnessArg := fs.String("harness", "", "limit the skill to these harnesses, comma-separated ("+strings.Join(harness.Keys(), "|")+"); default: every one found")
	yes := fs.Bool("yes", false, "proceed without asking")
	// The root is positional and may come before or after the flags.
	root, err := parseNamed(fs, args)
	if err != nil {
		return err
	}
	if root == "" {
		var listed string
		if root, listed, err = setupTarget(); err != nil {
			return err
		}
		if *nameArg == "" {
			*nameArg = listed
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
	found, err := harness.Found(home, harnessKeys(*harnessArg))
	if err != nil {
		return err
	}
	proceed := func() bool { return *yes || proceedAnswer(stdin, stdout) }

	reg, err := readRegistry(home)
	if err != nil {
		return err
	}
	if top, ok := monoRepoRoot(rootAbs); ok {
		return setupInRepository(home, reg, top, name, *harnessArg, found, proceed, stdout, log)
	}
	ws := domain.DefaultWorkspaceDir(home, name)
	// Checked before anything is written: a joined Map may already be cloned at ~/.atlas/<name>.
	legacy := domain.LegacyWorkspaceDir(home, name)
	if err := reg.claim(string(name), ws, legacy, maprepo.RemoteURL(ws), maprepo.RemoteURL(legacy)); err != nil {
		return err
	}
	// A joined Map (listed by atlas join, with no scan root from this machine) is someone
	// else's to produce: writing into it would push this machine's scan without a publish prompt.
	for _, e := range reg.Workspaces {
		if e.Name == string(name) && e.Root == "" && !filepath.IsAbs(e.Home) {
			return fmt.Errorf("%s is a Map this machine joined from %s; setup does not write into it; to set up a Map of your own, add --name <other name>", name, e.Home)
		}
	}

	// bootstrap.Update refuses an old-form workspace.yaml too, but only after the legacy folder moved.
	for _, dir := range []string{ws, legacy} {
		if err := refuseOldFormIn(dir); err != nil {
			return err
		}
	}

	d, err := bootstrap.Discover(rootAbs)
	if err != nil {
		return err
	}
	// A Map published earlier keeps its remote: a re-run pushes the refreshed Map there.
	published := firstNonEmpty(maprepo.RemoteURL(ws), maprepo.RemoteURL(legacy))
	pattern, hasPattern := requirementProposal(rootAbs, ws, d)
	fmt.Fprintf(stdout, "Setup plan for Workspace %s\n", name)
	fmt.Fprintf(stdout, "  Repositories: %d under %s\n", len(d.Repositories), rootAbs)
	for _, r := range d.Repositories {
		fmt.Fprintln(stdout, "    -", r.Folder)
	}
	printPlanTail(stdout, d, pattern, hasPattern, found)
	if published != "" {
		fmt.Fprintf(stdout, "  Map: %s, published to %s; the refreshed Map is pushed there\n", ws, published)
	} else {
		fmt.Fprintf(stdout, "  Map: %s, a local git repository; publish it later with atlas publish\n", ws)
	}
	if !proceed() {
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
	addRequirementPattern(ws, pattern, hasPattern, stdout)

	entry := registryEntry{Name: string(name), Home: ws, Path: ".", Root: rootAbs}
	if published != "" {
		entry.Home = remoteHome(published)
	}
	if err := listAndInstall(home, entry, ws, *harnessArg, stdout, log); err != nil {
		return err
	}

	summary, scanErr := scan.RunWithOptions(context.Background(), rootAbs, ws, log, scanDeps(), setupScan)
	if scanErr != nil {
		return scanFailureError{err: scanErr, summary: summary}
	}
	if _, err := maprepo.CommitDedicated(ws, scanCommitMessage); err != nil {
		return err
	}
	if published == "" {
		if err := ensureMapRepo(ws, stdout); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "\nWorkspace %s: %s (Map: local only)\n", name, ws)
		renderScanSummary(stdout, summary)
		fmt.Fprintf(stdout, "\nThe Map stays on this machine: no sharing, no CI refresh. Share it with your team:\n  atlas publish %s <url>   (or --github <owner>/<name> to create a private repository)\n", name)
		return nil
	}
	if err := publishMap(ws, published, "", true, strings.NewReader(""), stdout, log); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "\nWorkspace %s: %s (Map: %s)\n", name, ws, published)
	renderScanSummary(stdout, summary)
	return nil
}

// proceedAnswer asks the one setup question. Enter (or end of input) means yes.
func proceedAnswer(stdin io.Reader, stdout io.Writer) bool {
	fmt.Fprint(stdout, "Proceed? [Y/n] ")
	line, _ := bufio.NewReader(stdin).ReadString('\n')
	a := strings.TrimSpace(line)
	return a == "" || confirmed(a)
}

// printPlanTail prints the plan lines a folder of clones and one Repository share.
func printPlanTail(stdout io.Writer, d bootstrap.Discovery, pattern core.RequirementProposal, hasPattern bool, found []string) {
	if len(d.Owners) != 0 {
		fmt.Fprintf(stdout, "  Git owners: %s\n", joinOwners(d))
	}
	if hasPattern {
		fmt.Fprintf(stdout, "  Detected %s\n", describeProposal(pattern))
	}
	if len(found) == 0 {
		fmt.Fprintln(stdout, "  Skill: no agent harness found; install one, then run atlas install")
	} else {
		fmt.Fprintf(stdout, "  Skill: %s\n", strings.Join(found, ", "))
	}
}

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
// Repository at top, so there is no dedicated Map folder, no Map repository to init and
// nothing to publish — the Map is versioned and shared with the Repository itself. The scan
// uses the same root inference as atlas scan without --root.
func setupInRepository(home string, reg registry, top string, name domain.WorkspaceName, harnessArg string, found []string, proceed func() bool, stdout io.Writer, log *slog.Logger) error {
	ws := filepath.Join(top, ".atlas")
	d, err := bootstrap.DiscoverRepository(top)
	if err != nil {
		return err
	}
	origin := d.Repositories[0].Remote
	if err := reg.claim(string(name), origin); err != nil {
		return err
	}
	pattern, hasPattern := requirementProposal(filepath.Dir(top), ws, d)
	fmt.Fprintf(stdout, "Setup plan for Workspace %s\n", name)
	fmt.Fprintf(stdout, "  Repository: %s (%s), one git Repository\n", top, origin)
	printPlanTail(stdout, d, pattern, hasPattern, found)
	fmt.Fprintf(stdout, "  Map: %s, versioned and shared with the Repository; commit it yourself\n", ws)
	if !proceed() {
		return errors.New("aborted: no files were written")
	}

	result, err := bootstrap.UpdateRepository(top, ws)
	if err := reportWrite(stdout, result, err); err != nil {
		return err
	}
	addRequirementPattern(ws, pattern, hasPattern, stdout)
	scanRoot, err := inferScanRoot(ws)
	if err != nil {
		return err
	}
	entry := registryEntry{Name: string(name), Home: origin, Path: ".atlas", Root: scanRoot}
	if err := listAndInstall(home, entry, ws, harnessArg, stdout, log); err != nil {
		return err
	}
	summary, scanErr := scan.RunWithOptions(context.Background(), scanRoot, ws, log, scanDeps(), setupScan)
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

// refuseOldFormIn returns config.RefuseOldForm's error for dir's workspace.yaml; a folder without one passes.
func refuseOldFormIn(dir string) error {
	raw, err := os.ReadFile(filepath.Join(dir, "workspace.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return config.RefuseOldForm(raw)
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

// requirementProposal is the Requirement ID pattern found in the clones' history, offered only
// when the Map's workspace.yaml (if any) sets none.
func requirementProposal(root, ws string, d bootstrap.Discovery) (core.RequirementProposal, bool) {
	if cfg, err := config.Load(ws); err == nil && cfg.RequirementPattern != nil {
		return core.RequirementProposal{}, false
	}
	names := make([]domain.RepositoryName, len(d.Repositories))
	remotes := make([]string, len(d.Repositories))
	for i, r := range d.Repositories {
		names[i], remotes[i] = r.Name, r.Remote
	}
	return detectRequirementPattern(root, names, remotes)
}

func addRequirementPattern(ws string, p core.RequirementProposal, ok bool, stdout io.Writer) {
	if !ok {
		return
	}
	if err := writeRequirementPattern(ws, p.Pattern); err != nil {
		fmt.Fprintln(stdout, "requirements.pattern not written:", err)
		return
	}
	fmt.Fprintln(stdout, "added requirements.pattern", p.Pattern, "to", filepath.Join(ws, "workspace.yaml"))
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
