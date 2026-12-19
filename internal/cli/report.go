package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/rcmendes/atlas/internal/bootstrap"
)

// reportWrite prints a workspace.yaml write: its diff, then, when it succeeded, every inference.
func reportWrite(stdout io.Writer, result bootstrap.Result, err error) error {
	if result.Diff != "" {
		fmt.Fprint(stdout, result.Diff)
	}
	if err != nil {
		return err
	}
	printInitReport(stdout, result)
	return nil
}

func printInitReport(stdout io.Writer, result bootstrap.Result) {
	if result.Unchanged {
		fmt.Fprintf(stdout, "%s is already up to date\n", result.Path)
	} else {
		fmt.Fprintf(stdout, "wrote %s\n", result.Path)
	}
	d := result.Discovery
	fmt.Fprintf(stdout, "repositories: %d\n", len(d.Repositories))
	if len(d.Owners) != 0 {
		fmt.Fprintf(stdout, "inferred Git owners: %s\n", joinOwners(d))
	}
	for _, k := range d.Knowledge {
		fmt.Fprintf(stdout, "proposed knowledge: %s (%s); review workspace.yaml before relying on it\n", k.Remote, strings.Join(k.Indicators, ", "))
	}
	for _, m := range result.Missing {
		fmt.Fprintf(stdout, "%s: no clone found; kept in workspace.yaml: clone it under the root, or remove it from workspace.yaml if it is gone\n", m)
	}
	if len(d.Skipped) != 0 {
		fmt.Fprintln(stdout, "skipped folders:")
		for _, s := range d.Skipped {
			fmt.Fprintf(stdout, "  - %s: %s\n", s.Folder, s.Reason)
		}
	}
}

// joinOwners lists the inferred Git owners for a report line.
func joinOwners(d bootstrap.Discovery) string {
	owners := make([]string, len(d.Owners))
	for i, o := range d.Owners {
		owners[i] = string(o)
	}
	return strings.Join(owners, ", ")
}
