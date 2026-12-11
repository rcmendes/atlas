package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/rcmendes/atlas/internal/config"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/enrich"
	"github.com/rcmendes/atlas/internal/maprepo"
	"github.com/rcmendes/atlas/internal/scan"
)

// Run executes the CLI on the process's stdin and stdout and returns the exit code.
func Run(args []string, stderr io.Writer) int { return RunIO(args, os.Stdin, os.Stdout, stderr) }

// RunIO executes the CLI with explicit streams and returns the process exit code.
func RunIO(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	log := slog.New(slog.NewTextHandler(stderr, nil))
	if err := run(args, stdin, stdout, stderr, log); err != nil {
		var help helpError
		if errors.As(err, &help) {
			fmt.Fprint(stdout, help.text)
			return 0
		}
		fmt.Fprintln(stderr, err)
		var failure scanFailureError
		if errors.As(err, &failure) && stderrIsTerminal(stderr) {
			renderScanSummary(stderr, failure.summary)
		}
		return 1
	}
	return 0
}

// scanFailureError carries a partial scan Summary to the top level so its terminal table can be printed after the failure line.
type scanFailureError struct {
	err     error
	summary scan.Summary
}

func (e scanFailureError) Error() string { return e.err.Error() }
func (e scanFailureError) Unwrap() error { return e.err }

var (
	errUsage = errors.New("usage: atlas scan [--root <dir>] [--name <name>] [--workspace <dir>] [--commit]\n       atlas setup <root> [--name <name>] [--map <url> | --local] [--harness claude|codex|devin] [--yes]\n       atlas init [--root <dir>] [--workspace <dir>] [--force]\n       atlas map init [--workspace <dir>] (--local | --remote <url> | --github <owner>/<name>) [--yes]\n       atlas repos [--workspace <dir>]\n       atlas enrich pending [--all] [--unit <key>]... [--workspace <dir>]\n       atlas enrich apply <unit> [--workspace <dir>] < profile.json\n       atlas enrich run [--all] [--unit <key>]... [--workspace <dir>]\n       atlas install [--map <url|dir> [--path <folder>] [--name <name>]] [--harness claude|codex|devin]\n       atlas version\n       atlas doctor\n       " + strings.TrimPrefix(benchmarkUsage, "usage: "))
	errNoMap = enrich.ErrNoMap
)

// commandList is what bare `atlas`, `atlas -h` and `atlas help` print.
const commandList = `usage: atlas <command> [flags]; run atlas <command> -h for its flags

  atlas setup <root>   set up a Workspace: write workspace.yaml, scan, list it, install the skill
  atlas scan           scan the Workspace's clones and write the Map
  atlas enrich         write Unit profiles: pending and apply (Agent mode), run (API mode)
  atlas install        install the atlas skill; --map lists a Map kept elsewhere
  atlas init           write workspace.yaml from a folder of clones or one Repository
  atlas map init       make the Map folder a git repository, local or published
  atlas repos          list the Workspace's Repository remote URLs (for CI)
  atlas benchmark      measure Discovery quality on past Requirements
  atlas doctor         check the install and print a fix per failure
  atlas version        print the release version and commit
`

// helpError carries one command's help, asked for with -h or --help; RunIO prints it on
// stdout and exits 0.
type helpError struct{ text string }

func (e helpError) Error() string { return e.text }

func isHelp(arg string) bool { return arg == "-h" || arg == "-help" || arg == "--help" }

// newFlagSet returns a quiet flag set: parseArgs reports errors and help itself.
func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parseArgs parses args into fs. -h or --help returns a helpError with the command's usage
// lines and flags; any other parse error is errUsage.
func parseArgs(fs *flag.FlagSet, args []string) error {
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		var b strings.Builder
		for _, l := range strings.Split(errUsage.Error(), "\n") {
			l = strings.TrimPrefix(strings.TrimSpace(l), "usage: ")
			if l == "atlas "+fs.Name() || strings.HasPrefix(l, "atlas "+fs.Name()+" ") {
				b.WriteString("usage: " + l + "\n")
			}
		}
		b.WriteString("\nflags:\n")
		fs.SetOutput(&b)
		fs.PrintDefaults()
		fs.SetOutput(io.Discard)
		return helpError{b.String()}
	}
	if err != nil {
		return errUsage
	}
	return nil
}

// parseFlags parses the --workspace flag (plus any extra the caller registers) and returns its absolute path.
// Any parse error is reported as usage.
func parseFlags(name string, args []string, extra func(*flag.FlagSet)) (*flag.FlagSet, string, error) {
	fs := newFlagSet(name)
	ws := fs.String("workspace", ".", "Workspace folder")
	if extra != nil {
		extra(fs)
	}
	if err := parseArgs(fs, args); err != nil {
		return nil, "", err
	}
	wsAbs, err := filepath.Abs(*ws)
	return fs, wsAbs, err
}

// parseScanFlags parses scan's flags. --workspace can still be any folder; when it is
// omitted the Workspace folder is ~/.atlas/<name>/<name>, with <name> from --name or the
// root folder's name.
func parseScanFlags(args []string) (rootAbs, wsAbs string, commit bool, err error) {
	fs := newFlagSet("scan")
	root := fs.String("root", "", "folder holding a clone of each Repository")
	nameArg := fs.String("name", "", "Workspace name (default: root folder name)")
	wsArg := fs.String("workspace", "", "Workspace folder (default: ~/.atlas/<name>/<name>)")
	commitArg := fs.Bool("commit", false, "commit the scan output in the Map repository")
	if err := parseArgs(fs, args); err != nil {
		return "", "", false, err
	}
	if fs.NArg() > 0 || (*root == "" && *wsArg == "" && *nameArg == "") {
		return "", "", false, errUsage
	}
	// An empty rootAbs means the caller infers it from the Workspace folder's host Repository.
	if *root != "" {
		if rootAbs, err = filepath.Abs(*root); err != nil {
			return "", "", false, err
		}
	}
	if *wsArg != "" {
		wsAbs, err = filepath.Abs(*wsArg)
		return rootAbs, wsAbs, *commitArg, err
	}
	name := *nameArg
	if name == "" {
		if rootAbs == "" {
			return "", "", false, errUsage
		}
		name = filepath.Base(rootAbs)
	}
	ws, err := domain.WorkspaceNameFrom(name)
	if err != nil {
		return "", "", false, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", false, err
	}
	return rootAbs, domain.DefaultWorkspaceDir(home, ws), *commitArg, nil
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, log *slog.Logger) error {
	switch {
	case len(args) == 0 || isHelp(args[0]) || args[0] == "help":
		fmt.Fprint(stdout, commandList)
		return nil
	case len(args) > 0 && args[0] == "version":
		version(stdout)
		return nil
	case len(args) > 0 && args[0] == "doctor":
		return doctor(args[1:], stdout)
	case len(args) > 1 && args[0] == "map" && args[1] == "init":
		return mapInit(args[2:], stdin, stdout, log)
	case len(args) > 0 && args[0] == "setup":
		return setup(args[1:], stdin, stdout, log)
	case len(args) > 0 && args[0] == "install":
		return install(args[1:], stdout, log)
	case len(args) > 0 && args[0] == "init":
		return initWorkspace(args[1:], stdout)
	case len(args) > 0 && args[0] == "scan":
		rootAbs, wsAbs, commit, err := parseScanFlags(args[1:])
		if err == nil && rootAbs == "" {
			rootAbs, err = inferScanRoot(wsAbs)
		}
		if err != nil {
			return err
		}
		summary, scanErr := scan.RunWithSummary(rootAbs, wsAbs, log, scanDeps())
		if scanErr != nil {
			return scanFailureError{err: scanErr, summary: summary}
		}
		if commit {
			if _, err := maprepo.CommitScanOutput(wsAbs); err != nil {
				return err
			}
		}
		if stderrIsTerminal(stderr) {
			renderScanSummary(stderr, summary)
		}
		return nil
	case len(args) > 0 && args[0] == "repos":
		fs, wsAbs, err := parseFlags("repos", args[1:], nil)
		if err != nil || fs.NArg() > 0 {
			return orUsage(err)
		}
		return listRepos(wsAbs, stdout)
	case len(args) > 0 && args[0] == "benchmark":
		return benchmark(args[1:], stdout)
	case len(args) > 1 && args[0] == "enrich" && (args[1] == "pending" || args[1] == "apply" || args[1] == "run"):
		rest := args[2:]
		unit := ""
		if args[1] == "apply" {
			switch {
			case len(rest) != 0 && !strings.HasPrefix(rest[0], "-"):
				unit, rest = rest[0], rest[1:]
			case len(rest) == 0 || !isHelp(rest[0]):
				return errUsage
			}
		}
		var sel enrich.Selection
		fs, wsAbs, err := parseFlags("enrich", rest, func(fs *flag.FlagSet) {
			fs.BoolVar(&sel.All, "all", false, "every Unit, not only missing and stale profiles")
			fs.Func("unit", "a Unit key to rewrite (repeatable)", func(k string) error {
				sel.Units = append(sel.Units, domain.UnitKey(k))
				return nil
			})
		})
		if err != nil || fs.NArg() > 0 || (args[1] == "apply" && (sel.All || len(sel.Units) > 0)) {
			return orUsage(err)
		}
		switch args[1] {
		case "pending":
			return enrich.Pending(wsAbs, sel, stdout, stderr, log)
		case "run":
			return enrich.Run(context.Background(), wsAbs, sel, newProvider, stdout, stderr, log)
		}
		return enrich.Apply(wsAbs, domain.UnitKey(unit), stdin, log)
	}
	return errUsage
}

// orUsage returns err, or errUsage when the arguments were fine but incomplete.
func orUsage(err error) error {
	if err != nil {
		return err
	}
	return errUsage
}

// listRepos prints the remote URL of each Repository in the Workspace, one per line, for scripts that clone them.
func listRepos(ws string, stdout io.Writer) error {
	cfg, err := config.Load(ws)
	if err != nil {
		return err
	}
	for _, u := range cfg.RemoteURLs {
		fmt.Fprintln(stdout, u)
	}
	return nil
}
