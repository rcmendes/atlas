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

	"github.com/apoema/atlas/internal/config"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/enrich"
	"github.com/apoema/atlas/internal/scan"
)

// Run executes the CLI on the process's stdin and stdout and returns the exit code.
func Run(args []string, stderr io.Writer) int { return RunIO(args, os.Stdin, os.Stdout, stderr) }

// RunIO executes the CLI with explicit streams and returns the process exit code.
func RunIO(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	log := slog.New(slog.NewTextHandler(stderr, nil))
	if err := run(args, stdin, stdout, log); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

var (
	errUsage = errors.New("usage: atlas scan --root <dir> [--workspace <dir>]\n       atlas repos [--workspace <dir>]\n       atlas enrich pending [--workspace <dir>]\n       atlas enrich apply <unit> [--workspace <dir>] < profile.json\n       atlas enrich run [--workspace <dir>]\n       atlas install --map <url> --workspace <name> [--harness claude|codex|devin]\n       " + strings.TrimPrefix(benchmarkUsage, "usage: "))
	errNoMap = enrich.ErrNoMap
)

func run(args []string, stdin io.Reader, stdout io.Writer, log *slog.Logger) error {
	switch {
	case len(args) > 0 && args[0] == "install":
		return install(args[1:], stdout, log)
	case len(args) > 0 && args[0] == "scan":
		fs := flag.NewFlagSet("scan", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		root := fs.String("root", "", "folder holding a clone of each Repository")
		ws := fs.String("workspace", ".", "Workspace folder holding workspace.yaml")
		if err := fs.Parse(args[1:]); err != nil || *root == "" {
			return errUsage
		}
		rootAbs, _ := filepath.Abs(*root)
		wsAbs, _ := filepath.Abs(*ws)
		return scan.Run(rootAbs, wsAbs, log, scanDeps())
	case len(args) > 0 && args[0] == "repos":
		fs := flag.NewFlagSet("repos", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		ws := fs.String("workspace", ".", "Workspace folder holding workspace.yaml")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 {
			return errUsage
		}
		wsAbs, _ := filepath.Abs(*ws)
		return listRepos(wsAbs, stdout)
	case len(args) > 0 && args[0] == "benchmark":
		return benchmark(args[1:], stdout)
	case len(args) > 1 && args[0] == "enrich" && (args[1] == "pending" || args[1] == "apply" || args[1] == "run"):
		rest := args[2:]
		unit := ""
		if args[1] == "apply" {
			if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
				return errUsage
			}
			unit, rest = rest[0], rest[1:]
		}
		fs := flag.NewFlagSet("enrich", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		ws := fs.String("workspace", ".", "Workspace folder holding the Map")
		if err := fs.Parse(rest); err != nil || fs.NArg() > 0 {
			return errUsage
		}
		wsAbs, _ := filepath.Abs(*ws)
		switch args[1] {
		case "pending":
			return enrich.Pending(wsAbs, stdout, log)
		case "run":
			return enrich.Run(context.Background(), wsAbs, newProvider, stdout, log)
		}
		return enrich.Apply(wsAbs, domain.UnitKey(unit), stdin, log)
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
