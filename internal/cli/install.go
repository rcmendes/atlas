package cli

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/rcmendes/atlas/internal/adapters/harness"
	"github.com/rcmendes/atlas/internal/domain"
)

// errNoHarness lets callers that already did other work (setup) turn it into a note.
type errNoHarness struct{ home string }

func (e errNoHarness) Error() string { return "no supported harness found under " + e.home }

// install writes the atlas skill and /atlas-enrich command into each harness found under the
// home folder. It names no Map: the skill finds each Workspace through the Workspace list.
func install(args []string, stdout io.Writer, log *slog.Logger) error {
	for _, a := range args {
		if a == "--map" || a == "-map" || strings.HasPrefix(a, "--map=") || strings.HasPrefix(a, "-map=") {
			return errors.New("atlas install --map was replaced: run atlas join <url|dir>")
		}
	}
	fs := newFlagSet("install")
	harnessArg := fs.String("harness", "", "Harnesses to write, comma-separated ("+strings.Join(harness.Keys(), "|")+"); default: all found")
	if err := parseArgs(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return errUsage
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	written, err := harness.Install(home, harnessKeys(*harnessArg))
	if err != nil {
		return err
	}
	if len(written) == 0 {
		return errNoHarness{home}
	}
	for _, f := range written {
		fmt.Fprintln(stdout, "wrote", f)
	}
	log.Info("install completed", "files", len(written))
	return nil
}

// harnessKeys splits a comma-separated --harness value.
func harnessKeys(arg string) []string {
	var keys []string
	for _, k := range strings.Split(arg, ",") {
		if k = strings.TrimSpace(k); k != "" {
			keys = append(keys, k)
		}
	}
	return keys
}

// join lists a Map kept elsewhere (a teammate's published Map, or a folder) in the Workspace
// list and installs the skill, so the next agent session can read it.
func join(args []string, stdout io.Writer, log *slog.Logger) error {
	fs := newFlagSet("join")
	nameArg := fs.String("name", "", "the Workspace name (default: from the URL or folder name)")
	harnessArg := fs.String("harness", "", "Harnesses to install the skill into, comma-separated; default: all found")
	arg, err := parseNamed(fs, args)
	if err != nil {
		return err
	}
	if arg == "" {
		return errUsage
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if _, err := domain.MapURLFrom(arg); err == nil && !filepath.IsAbs(arg) {
		if err := runCmd("git", "ls-remote", arg); err != nil {
			return fmt.Errorf("%s does not resolve: git ls-remote failed: %w; check the URL", arg, err)
		}
	}
	e, err := joinMap(home, arg, *nameArg)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "joined %s (Map: %s) in %s\n", e.Name, e.Home, registryFile(home))
	return installOrNote([]string{"--harness", *harnessArg}, stdout, log)
}
