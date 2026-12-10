package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/apoema/atlas/internal/bootstrap"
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
	var result bootstrap.Result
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
		result, err = bootstrap.WriteRepository(top, wsAbs, *force)
	} else {
		var rootAbs string
		if rootAbs, err = filepath.Abs(*root); err != nil {
			return err
		}
		result, err = bootstrap.Write(rootAbs, wsAbs, *force)
	}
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
	if len(d.Skipped) != 0 {
		fmt.Fprintln(stdout, "skipped folders:")
		for _, s := range d.Skipped {
			fmt.Fprintf(stdout, "  - %s: %s\n", s.Folder, s.Reason)
		}
	}
}
