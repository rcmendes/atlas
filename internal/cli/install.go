package cli

import (
	"flag"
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
// home folder. With --map it first lists a Map home kept elsewhere in the Workspace list.
func install(args []string, stdout io.Writer, log *slog.Logger) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	mapArg := fs.String("map", "", "Map home to list in the Workspace list: a git URL or an absolute folder")
	pathArg := fs.String("path", "", "with --map: the Map folder inside its home (default: the root, for a dedicated Map repository)")
	nameArg := fs.String("name", "", "with --map: the Workspace name (default: from the URL or --path)")
	harnessArg := fs.String("harness", "", "Harnesses to write, comma-separated ("+strings.Join(harness.Keys(), "|")+"); default: all found")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return errUsage
	}
	mapHome := strings.TrimSpace(*mapArg)
	if mapHome == "" && (*pathArg != "" || *nameArg != "") {
		return errUsage
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if mapHome != "" {
		if !filepath.IsAbs(mapHome) {
			if _, err := domain.MapURLFrom(mapHome); err != nil {
				return err
			}
			if err := runCmd("git", "ls-remote", mapHome); err != nil {
				return fmt.Errorf("--map %s does not resolve: git ls-remote failed: %w; check the URL", mapHome, err)
			}
		}
		e, err := registerMap(home, mapHome, *pathArg, *nameArg)
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, "registered", e.Name, "in", registryFile(home))
	}
	var only []string
	for _, k := range strings.Split(*harnessArg, ",") {
		if k = strings.TrimSpace(k); k != "" {
			only = append(only, k)
		}
	}
	written, err := harness.Install(home, only)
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
