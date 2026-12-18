package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
)

// errWorkspaceFlag answers the --workspace flag removed by ADR-0010 with one line, not the usage list.
var errWorkspaceFlag = errors.New("--workspace was removed: name the Workspace (atlas <command> <name>) or run in its folder with atlas -C <dir> <command>")

// inDir runs fn as if Atlas were started in dir, the way `git -C` does, and restores the
// working folder afterwards because tests call RunIO in-process.
func inDir(dir string, fn func() error) error {
	prev, err := os.Getwd()
	if err != nil {
		return err
	}
	if err := os.Chdir(dir); err != nil {
		return fmt.Errorf("-C %s: %w", dir, err)
	}
	defer os.Chdir(prev)
	return fn()
}

// parseNamed parses args into fs and returns the one optional positional Workspace name. The
// name may sit before, between or after the flags: Go's flag package stops at the first
// positional argument, so each parse is followed by another until every flag is consumed.
// A second positional argument is a usage error.
func parseNamed(fs *flag.FlagSet, args []string) (string, error) {
	p, err := parsePositionals(fs, args, 1)
	if err != nil || len(p) == 0 {
		return "", err
	}
	return p[0], nil
}

// parsePositionals is parseNamed for up to max positional arguments.
func parsePositionals(fs *flag.FlagSet, args []string, max int) ([]string, error) {
	var pos []string
	for len(args) > 0 {
		if !strings.HasPrefix(args[0], "-") || args[0] == "-" {
			if len(pos) == max {
				return nil, errUsage
			}
			pos, args = append(pos, args[0]), args[1:]
			continue
		}
		if err := parseArgs(fs, args); err != nil {
			return nil, err
		}
		args = fs.Args()
	}
	_ = fs.Parse(nil) // leave fs.Args() empty: the positionals are not stray arguments
	return pos, nil
}

// resolveWorkspace returns the Map folder a command works on (ADR-0010): the named Workspace
// in the Workspace list; else, from the current folder, a workspace.yaml in it, at its git
// top-level, or in .atlas/ there; else the list entry whose repositories include the current
// Repository's origin, or, outside a git work tree, whose scan root contains the current folder.
func resolveWorkspace(name string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	reg, err := readRegistry(home)
	if err != nil {
		return "", err
	}
	if name != "" {
		if strings.ContainsRune(name, '/') {
			return "", fmt.Errorf("%q is not a Workspace name; for a folder use atlas -C %s <command>", name, name)
		}
		for _, e := range reg.Workspaces {
			if e.Name == name {
				return listedMapFolder(home, e)
			}
		}
		return "", noWorkspace(reg, fmt.Sprintf("no Workspace named %q", name))
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	top, _ := scanGit(cwd, "rev-parse", "--show-toplevel")
	for _, dir := range []string{cwd, top, filepath.Join(top, ".atlas")} {
		if dir != "" && dir != ".atlas" && fileExists(filepath.Join(dir, "workspace.yaml")) {
			return dir, nil
		}
	}
	matches := reg.forFolder(cwd, top)
	switch len(matches) {
	case 1:
		return listedMapFolder(home, matches[0])
	case 0:
		return "", noWorkspace(reg, "no Workspace here: "+cwd+" holds no workspace.yaml and no Workspace in ~/.atlas/workspaces.yaml lists it")
	}
	return "", fmt.Errorf("several Workspaces list %s: %s; name the one to use", cwd, strings.Join(names(matches), ", "))
}

// forFolder returns the entries that list the Repository at top by its origin or, when cwd is
// not in a git work tree, whose scan root contains cwd.
func (r registry) forFolder(cwd, top string) []registryEntry {
	var out []registryEntry
	if top != "" {
		origin, _ := scanGit(top, "remote", "get-url", "origin")
		for _, e := range r.Workspaces {
			for _, repo := range e.Repositories {
				if origin != "" && domain.RemoteIdentity(repo) == domain.RemoteIdentity(origin) {
					out = append(out, e)
					break
				}
			}
		}
		return out
	}
	for _, e := range r.Workspaces {
		if e.Root != "" && within(cwd, e.Root) {
			out = append(out, e)
		}
	}
	return out
}

// listedMapFolder is the entry's Map folder on this machine, which must hold workspace.yaml.
func listedMapFolder(home string, e registryEntry) (string, error) {
	dir := e.mapFolder(home)
	if !fileExists(filepath.Join(dir, "workspace.yaml")) {
		return "", fmt.Errorf("the Map folder of %s (%s) is not on this machine; run atlas join %s", e.Name, dir, e.Home)
	}
	return dir, nil
}

func noWorkspace(reg registry, why string) error {
	if len(reg.Workspaces) == 0 {
		return fmt.Errorf("%s; set one up with atlas setup <folder of clones>, or run in a Map folder with atlas -C <dir> <command>", why)
	}
	return fmt.Errorf("%s; listed Workspaces: %s; name one (atlas <command> <name>) or run in its folder with atlas -C <dir> <command>", why, strings.Join(names(reg.Workspaces), ", "))
}

func names(es []registryEntry) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Name
	}
	return out
}

// within reports whether path is root or inside it, comparing real paths segment by segment,
// so a symlinked spelling matches and /code/prodA does not contain /code/prodAB.
func within(path, root string) bool {
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	rel, err := filepath.Rel(real(root), real(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// setupTarget is what bare `atlas setup` sets up: the Workspace the current folder belongs to,
// re-run with its own name and recorded root, or else the current folder itself. Only entries
// this machine set up (they have a root) count, and an In-Repository one only from inside its
// host checkout; a checkout of a Workspace this machine joined stops, because setup would
// write into the joined Map.
func setupTarget() (root, name string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	reg, err := readRegistry(home)
	if err != nil {
		return "", "", err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	top, _ := scanGit(cwd, "rev-parse", "--show-toplevel")
	var mine []registryEntry
	for _, e := range reg.Workspaces {
		switch {
		case e.Root == "":
		case e.Path == ".":
			if within(cwd, e.Root) || within(cwd, e.mapFolder(home)) {
				mine = append(mine, e)
			}
		case top != "" && sameFolder(top, filepath.Dir(e.mapFolder(home))):
			mine = append(mine, e)
		}
	}
	switch len(mine) {
	case 1:
		e := mine[0]
		if e.Path != "." {
			return filepath.Dir(e.mapFolder(home)), e.Name, nil
		}
		return e.Root, e.Name, nil
	case 0:
		for _, e := range reg.forFolder(cwd, top) {
			if e.Root == "" {
				return "", "", fmt.Errorf("%s belongs to the Workspace %s, which this machine joined from %s; to set up a Workspace of your own, run atlas setup <folder of clones> --name <name>", cwd, e.Name, e.Home)
			}
		}
		return cwd, "", nil
	}
	return "", "", fmt.Errorf("%s belongs to several Workspaces: %s; run atlas setup <folder of clones> for the one to refresh", cwd, strings.Join(names(mine), ", "))
}
