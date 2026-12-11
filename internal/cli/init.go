package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/rcmendes/atlas/internal/bootstrap"
)

// initWorkspace implements atlas init. It writes machine-usable YAML and makes every inference
// visible on stdout so setup can either confirm it interactively or the user can edit it.
func initWorkspace(args []string, stdout io.Writer) error {
	var root *string
	var force *bool
	fs, wsAbs, err := parseFlags("init", args, func(fs *flag.FlagSet) {
		root = fs.String("root", "", "folder holding a clone of each Repository")
		force = fs.Bool("force", false, "overwrite an existing workspace.yaml")
	})
	if err != nil || fs.NArg() != 0 {
		return orUsage(err)
	}
	if *root == "" {
		// Without --root, init runs inside one Repository and writes its in-Repository Map.
		top, gitErr := scanGit(".", "rev-parse", "--show-toplevel")
		if gitErr != nil || top == "" {
			return errUsage
		}
		explicit := false
		fs.Visit(func(f *flag.Flag) { explicit = explicit || f.Name == "workspace" })
		if !explicit {
			wsAbs = filepath.Join(top, ".atlas")
		}
		return writeRepositoryMap(top, wsAbs, *force, stdout)
	}
	rootAbs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	result, err := bootstrap.Write(rootAbs, wsAbs, *force)
	return reportWrite(stdout, result, err)
}

// writeRepositoryMap is the mono-repo half of atlas init: it writes workspace.yaml for the
// single Repository at dir and reports every inference on stdout.
func writeRepositoryMap(dir, wsAbs string, force bool, stdout io.Writer) error {
	result, err := bootstrap.WriteRepository(dir, wsAbs, force)
	return reportWrite(stdout, result, err)
}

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
	if len(d.InternalOrgs) != 0 {
		fmt.Fprintf(stdout, "inferred internal.git_orgs: %s (%d of %d remotes)\n", strings.Join(d.InternalOrgs, ", "), d.OrgCount, d.RemoteCount)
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
