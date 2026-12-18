package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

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
	err := func() error {
		for _, a := range args {
			if a == "--workspace" || a == "-workspace" || strings.HasPrefix(a, "--workspace=") || strings.HasPrefix(a, "-workspace=") {
				return errWorkspaceFlag
			}
		}
		if len(args) > 1 && args[0] == "-C" {
			dir, rest := args[1], args[2:]
			return inDir(dir, func() error { return run(rest, stdin, stdout, stderr, log) })
		}
		return run(args, stdin, stdout, stderr, log)
	}()
	if err != nil {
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
	errUsage = errors.New("usage: atlas [-C <dir>] <command> ...; -C runs the command as if started in <dir>\n" +
		"       atlas scan [<workspace>] [--root <dir>] [--resume | --fresh] [--jobs <n>]\n" +
		"       atlas setup [<root>] [--name <name>] [--harness claude|codex|devin] [--yes]\n" +
		"       atlas join <url|dir> [--name <name>] [--harness claude|codex|devin]\n" +
		"       atlas publish [<workspace>] (<url> | --github <owner>/<name>) [--yes]\n" +
		"       atlas repos [<workspace>] [--profile <name>]\n" +
		"       atlas clone [<workspace>] [--root <dir>] [--profile <name>]\n" +
		"       atlas sync [<workspace>] [--root <dir>] [--profile <name>]\n" +
		"       atlas enrich [<workspace>] [--all] [--unit <key>]... [--jobs <n>] [--resume | --fresh]\n" +
		"       atlas enrich pending [<workspace>] [--all] [--unit <key>]...\n" +
		"       atlas enrich claim [<workspace>] [--lease <duration>] [--all] [--unit <key>]... [--retry-failed]\n" +
		"       atlas enrich apply <unit> [<workspace>] [--token <token>] < profile.json\n" +
		"       atlas enrich fail <unit> [<workspace>] --token <token> --reason <text> [--retryable]\n" +
		"       atlas enrich status [<workspace>]\n" +
		"       atlas install [--harness claude|codex|devin]\n" +
		"       atlas view [<workspace>] [--port <n>] [--no-open]\n" +
		"       atlas version\n" +
		"       atlas doctor [<workspace>]\n" +
		"       " + strings.TrimPrefix(benchmarkUsage, "usage: "))
	errNoMap = enrich.ErrNoMap
)

// commandList is what bare `atlas`, `atlas -h` and `atlas help` print.
const commandList = `usage: atlas [-C <dir>] <command> [<workspace>] [flags]; run atlas <command> -h for its flags

A command works on the Workspace you name, or else on the one the current folder belongs to:
a Map folder, a clone of one of its Repositories, or its folder of clones.

  atlas setup [<root>] set up a Workspace: write workspace.yaml, scan, list it, install the skill
  atlas join <url|dir> read a Map kept elsewhere, such as your team's, and install the skill
  atlas publish <url>  push a local Map to a remote (or --github <owner>/<name>) for the team
  atlas scan           scan the Workspace's clones and write the Map
  atlas enrich         write Unit profiles with the Anthropic API (agents use /atlas-enrich)
  atlas install        install or refresh the atlas skill in Claude Code, Codex or Devin
  atlas clone          clone the Core Repositories missing from this machine's clone folder
  atlas sync           clone the missing Core Repositories and fast-forward the ones already cloned
  atlas repos          list the Workspace's Repository remote URLs, or one profile's (for CI)
  atlas view           open the read-only Map view in the browser (until Ctrl-C)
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

// parseFlags parses a command's flags (the ones extra registers) around one optional
// positional Workspace name, and returns the Map folder that name or the current folder
// selects (resolveWorkspace). fs.Args() is left empty, so callers can still reject strays.
func parseFlags(name string, args []string, extra func(*flag.FlagSet)) (*flag.FlagSet, string, error) {
	fs := newFlagSet(name)
	if extra != nil {
		extra(fs)
	}
	ws, err := parseNamed(fs, args)
	if err != nil {
		return nil, "", err
	}
	dir, err := resolveWorkspace(ws)
	return fs, dir, err
}

// parseScanFlags parses scan's flags around an optional Workspace name. The Map folder comes
// from resolveWorkspace; the folder of clones from --root, else from the scan root this
// machine recorded (scanRootFor).
func parseScanFlags(args []string) (rootAbs, wsAbs string, opts scan.Options, err error) {
	for _, a := range args {
		if a == "--commit" || a == "-commit" {
			return "", "", opts, errScanCommitFlag
		}
	}
	fs := newFlagSet("scan")
	root := fs.String("root", "", "folder holding a clone of each Repository (default: the recorded scan root)")
	fs.BoolVar(&opts.Resume, "resume", false, "continue the unfinished scan from its Run journal, scanning again only Repositories that changed or did not finish")
	fs.BoolVar(&opts.Fresh, "fresh", false, "discard the unfinished scan's Run journal and scan every Repository")
	fs.IntVar(&opts.Jobs, "jobs", 0, "Repositories scanned at once (default: the smaller of the CPU count and 4)")
	name, err := parseNamed(fs, args)
	if err != nil {
		return "", "", opts, err
	}
	if opts.Resume && opts.Fresh {
		return "", "", opts, errors.New("--resume and --fresh cannot be used together: --resume continues the unfinished scan, --fresh discards it")
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "jobs" && opts.Jobs < 1 {
			err = fmt.Errorf("--jobs must be at least 1, got %d", opts.Jobs)
		}
	})
	if err != nil {
		return "", "", opts, err
	}
	if wsAbs, err = resolveWorkspace(name); err != nil {
		return "", "", opts, err
	}
	if *root != "" {
		rootAbs, err = filepath.Abs(*root)
	} else {
		rootAbs, err = scanRootFor(wsAbs)
	}
	return rootAbs, wsAbs, opts, err
}

var errScanCommitFlag = errors.New("scan no longer takes --commit: it commits by itself in a dedicated Map repository, and never in an In-Repository Map's host Repository")

const scanCommitMessage = "atlas scan: refresh the Map"

// commitRefresh commits a refresh in a dedicated Map repository, saying so; any other Map
// folder is left for its owner to commit.
func commitRefresh(ws, message string, stdout io.Writer) error {
	committed, err := maprepo.CommitDedicated(ws, message)
	if committed {
		fmt.Fprintf(stdout, "committed %q in %s\n", message, ws)
	}
	return err
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, log *slog.Logger) error {
	switch {
	case len(args) == 0 || isHelp(args[0]) || args[0] == "help":
		fmt.Fprint(stdout, commandList)
		return nil
	case len(args) > 0 && args[0] == "version":
		version(stdout)
		return nil
	case len(args) > 0 && args[0] == "view":
		return view(args[1:], stdout)
	case len(args) > 0 && args[0] == "doctor":
		return doctor(args[1:], stdout)
	case len(args) > 0 && args[0] == "init", len(args) > 1 && args[0] == "map" && args[1] == "init":
		return errors.New("atlas init and atlas map init were removed: atlas setup writes workspace.yaml and the Map repository; atlas publish <url> publishes it")
	case len(args) > 0 && args[0] == "join":
		return join(args[1:], stdout, log)
	case len(args) > 0 && args[0] == "publish":
		return publish(args[1:], stdin, stdout, log)
	case len(args) > 0 && args[0] == "setup":
		return setup(args[1:], stdin, stdout, log)
	case len(args) > 0 && args[0] == "install":
		return install(args[1:], stdout, log)
	case len(args) > 0 && args[0] == "scan":
		rootAbs, wsAbs, opts, err := parseScanFlags(args[1:])
		if err != nil {
			return err
		}
		// Ctrl-C stops the scan between Repositories and keeps its Run journal for --resume.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		deps := scanDeps()
		view := newProgress(stderr, stderrIsTerminal(stderr), "scan")
		// A panic must not leave the region on screen; Close is safe to call twice.
		defer view.Close()
		deps.Progress = scanProgress(view)
		// Log lines go through the display, so they do not tear the redrawn region, and one lock guards
		// the writer whether or not it is a terminal.
		log = slog.New(slog.NewTextHandler(view, nil))
		summary, scanErr := scan.RunWithOptions(ctx, rootAbs, wsAbs, log, deps, opts)
		view.Close()
		if scanErr != nil {
			return scanFailureError{err: scanErr, summary: summary}
		}
		if err := commitRefresh(wsAbs, scanCommitMessage, stdout); err != nil {
			return err
		}
		if stderrIsTerminal(stderr) {
			renderScanSummary(stderr, summary)
		}
		return nil
	case len(args) > 0 && args[0] == "clone":
		return clone(args[1:], stdout, log)
	case len(args) > 0 && args[0] == "sync":
		return syncClones(args[1:], stdout, log)
	case len(args) > 0 && args[0] == "repos":
		var profile string
		fs, wsAbs, err := parseFlags("repos", args[1:], func(fs *flag.FlagSet) {
			fs.StringVar(&profile, "profile", "", "list only this Workspace profile's Core Repositories")
		})
		if err != nil || fs.NArg() > 0 {
			return orUsage(err)
		}
		return listRepos(wsAbs, profile, stdout)
	case len(args) > 0 && args[0] == "benchmark":
		return benchmark(args[1:], stdout)
	case len(args) > 0 && args[0] == "enrich":
		// Bare enrich is API mode; run stays an alias for workflows already copied into Map repositories.
		sub, rest := "run", args[1:]
		if len(rest) > 0 && (rest[0] == "pending" || rest[0] == "apply" || rest[0] == "run" || rest[0] == "claim" || rest[0] == "fail" || rest[0] == "status") {
			sub, rest = rest[0], rest[1:]
		}
		unit := ""
		if sub == "apply" || sub == "fail" {
			switch {
			case len(rest) != 0 && !strings.HasPrefix(rest[0], "-"):
				unit, rest = rest[0], rest[1:]
			case len(rest) == 0 || !isHelp(rest[0]):
				return errUsage
			}
		}
		var sel enrich.Selection
		var opts enrich.Options
		var agent agentFlags
		fs, wsAbs, err := parseFlags("enrich", rest, func(fs *flag.FlagSet) {
			agent.register(fs)
			fs.BoolVar(&opts.Resume, "resume", false, "continue the unfinished run from its Run journal, trying again only the Units that did not finish")
			fs.BoolVar(&opts.Fresh, "fresh", false, "discard the unfinished run's Run journal and queue every pending Unit again (with no API key it only discards the journal)")
			fs.IntVar(&opts.Jobs, "jobs", 0, "Units enriched at once (default: 4)")
			fs.BoolVar(&sel.All, "all", false, "every Unit, not only missing and stale profiles (claim queues them when it starts the agent run)")
			fs.Func("unit", "a Unit key to rewrite (repeatable; claim queues it when it starts the agent run)", func(k string) error {
				sel.Units = append(sel.Units, domain.UnitKey(k))
				return nil
			})
		})
		if err == nil && opts.Resume && opts.Fresh {
			return errors.New("--resume and --fresh cannot be used together: --resume continues the unfinished run, --fresh discards it")
		}
		if err == nil && sub != "run" && (opts.Resume || opts.Fresh) {
			return errUsage
		}
		if err == nil {
			fs.Visit(func(f *flag.Flag) {
				switch {
				case f.Name != "jobs":
				case sub != "run":
					err = errUsage
				case opts.Jobs < 1:
					err = fmt.Errorf("--jobs must be at least 1, got %d", opts.Jobs)
				}
			})
		}
		if err != nil || fs.NArg() > 0 || ((sub == "apply" || sub == "fail" || sub == "status") && (sel.All || len(sel.Units) > 0)) || !agent.fits(sub) {
			return orUsage(err)
		}
		// enrich reads workspace.yaml with config.Load; this refuses an In-Repository Map with a foreign host first.
		if _, err := loadWorkspace(wsAbs); err != nil {
			return err
		}
		switch sub {
		case "claim":
			claimOpts := agent.options()
			claimOpts.Selection = sel
			return enrich.Claim(wsAbs, claimOpts, stdout, stderr, log)
		case "fail":
			return enrich.Fail(wsAbs, domain.UnitKey(unit), agent.token, agent.reason, agent.retryable, agent.options(), stdout, log)
		case "status":
			return enrich.Status(wsAbs, stdout)
		case "pending":
			return enrich.Pending(wsAbs, sel, stdout, stderr, log)
		case "run":
			// Ctrl-C stops Enrichment between Units and keeps its Run journal for --resume.
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			view := newProgress(stderr, stderrIsTerminal(stderr), "enrich")
			// A panic that Run raises again must not leave the region on screen; Close is safe to call twice.
			defer view.Close()
			opts.Progress = enrichProgress(view)
			opts.Retry = retryPolicy
			// Log lines go through the display, so they do not tear the redrawn region.
			log = slog.New(slog.NewTextHandler(view, nil))
			out := stdout
			if stdoutIsTerminal(stdout) && stderrIsTerminal(stderr) {
				// The enriched lines always go to stdout; when both streams are terminals they share the screen with
				// the region, so each line is written between a clear and a redraw of it.
				out = view.Through(stdout)
			}
			runErr := enrich.Run(ctx, wsAbs, sel, newProvider, opts, out, view, log)
			view.Close()
			if err := runErr; err != nil {
				var partial *enrich.UnitsFailedError
				if !errors.As(err, &partial) {
					return err
				}
				// The Units that succeeded are still committed; the failed ones stay in the Run journal.
				if cerr := commitRefresh(wsAbs, "atlas enrich: refresh Unit profiles", stdout); cerr != nil {
					return errors.Join(err, cerr)
				}
				return err
			}
			return commitRefresh(wsAbs, "atlas enrich: refresh Unit profiles", stdout)
		}
		return enrich.ApplyClaimed(wsAbs, domain.UnitKey(unit), agent.token, time.Now, stdin, log)
	}
	return errUsage
}

// unknownProfile says that no Workspace profile has that name, and lists the ones that exist.
func unknownProfile(cfg config.Workspace, name string) error {
	names := make([]string, len(cfg.Profiles))
	for i, p := range cfg.Profiles {
		names[i] = p.Name
	}
	if len(names) == 0 {
		return fmt.Errorf("no Workspace profile is named %q: workspace.yaml declares no profiles", name)
	}
	return fmt.Errorf("no Workspace profile is named %q; known profiles: %s", name, strings.Join(names, ", "))
}

// orUsage returns err, or errUsage when the arguments were fine but incomplete.
func orUsage(err error) error {
	if err != nil {
		return err
	}
	return errUsage
}

// listRepos prints the remote URL of each Repository in the Workspace, or only of one Workspace profile's Core
// Repositories when profile is set, one per line, for scripts that clone them.
func listRepos(ws, profile string, stdout io.Writer) error {
	cfg, err := loadWorkspace(ws)
	if err != nil {
		return err
	}
	urls := cfg.RemoteURLs
	if profile != "" {
		p, ok := cfg.WorkspaceProfile(profile)
		if !ok {
			return unknownProfile(cfg, profile)
		}
		urls = p.RemoteURLs
	}
	for _, u := range urls {
		fmt.Fprintln(stdout, u)
	}
	return nil
}
