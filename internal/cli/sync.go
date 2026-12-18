package cli

import (
	"io"
	"log/slog"
)

// syncClones implements `atlas sync [<workspace>] [--root <dir>] [--profile <name>]`: everything `atlas clone` does,
// then a fast-forward of the current branch of each Core Repository already cloned (ADR-0019).
func syncClones(args []string, stdout io.Writer, log *slog.Logger) error {
	root, urls, err := cloneSetup("sync", args, stdout)
	if err != nil {
		return err
	}
	return cloneMissing("sync", root, urls, log)
}
