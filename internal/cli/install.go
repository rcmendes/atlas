package cli

import (
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/apoema/atlas/internal/adapters/harness"
	"github.com/apoema/atlas/internal/domain"
)

// install writes the atlas skill and /atlas-enrich command into each harness found under the home folder.
func install(args []string, stdout io.Writer, log *slog.Logger) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	mapArg := fs.String("map", "", "Map repository URL")
	wsArg := fs.String("workspace", "", "Workspace name (its folder in the Map)")
	harnessArg := fs.String("harness", "", "Harnesses to write, comma-separated ("+strings.Join(harness.Keys(), "|")+"); default: all found")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return errUsage
	}
	mapURL, err := domain.MapURLFrom(*mapArg)
	if err != nil {
		return err
	}
	ws, err := domain.WorkspaceNameFrom(*wsArg)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	var only []string
	for _, k := range strings.Split(*harnessArg, ",") {
		if k = strings.TrimSpace(k); k != "" {
			only = append(only, k)
		}
	}
	written, err := harness.Install(home, mapURL, ws, only)
	if err != nil {
		return err
	}
	if len(written) == 0 {
		return fmt.Errorf("no supported harness found under %s", home)
	}
	for _, f := range written {
		fmt.Fprintln(stdout, "wrote", f)
	}
	log.Info("install completed", "map", mapURL, "workspace", ws, "files", len(written))
	return nil
}
