package cli

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/apoema/atlas/internal/adapters/harness"
	"github.com/apoema/atlas/internal/domain"
)

// install writes the atlas skill and /atlas-enrich command into each harness found under the home folder.
func install(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	mapArg := fs.String("map", "", "Map repository URL")
	wsArg := fs.String("workspace", "", "Workspace name (its folder in the Map)")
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
	written, err := harness.Install(home, mapURL, ws)
	if err != nil {
		return err
	}
	if len(written) == 0 {
		return fmt.Errorf("no supported harness found under %s", home)
	}
	for _, f := range written {
		fmt.Fprintln(stdout, "wrote", f)
	}
	return nil
}
