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

// install writes the atlas skill and /atlas-enrich command into each harness found under the home folder.
func install(args []string, stdout io.Writer, log *slog.Logger) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	mapArg := fs.String("map", "", "Map repository URL (with --workspace), or Map home URL/folder to register (alone)")
	pathArg := fs.String("path", "", "with --map alone: folder of the Map inside its home (default: the root, for a dedicated Map repository)")
	wsArg := fs.String("workspace", "", "Workspace name, or absolute/~/ path to its folder")
	nameArg := fs.String("name", "", "Workspace name when --workspace is a path (default: its folder, or the host repository's for an in-repository Map)")
	harnessArg := fs.String("harness", "", "Harnesses to write, comma-separated ("+strings.Join(harness.Keys(), "|")+"); default: all found")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return errUsage
	}
	if *pathArg != "" && (*mapArg == "" || *wsArg != "") || *nameArg != "" && *wsArg == "" {
		return errUsage
	}
	if strings.TrimSpace(*mapArg) != "" && !filepath.IsAbs(strings.TrimSpace(*mapArg)) {
		if _, err := domain.MapURLFrom(*mapArg); err != nil {
			return err
		}
		if err := runCmd("git", "ls-remote", strings.TrimSpace(*mapArg)); err != nil {
			return fmt.Errorf("--map %s does not resolve: git ls-remote failed: %w; check the URL", strings.TrimSpace(*mapArg), err)
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	registered := *mapArg != "" && *wsArg == "" // Workspace-agnostic skill plus a list entry
	if registered {
		e, err := registerMap(home, *mapArg, *pathArg)
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, "registered", e.Name, "in", filepath.Join(home, ".atlas", "workspaces.yaml"))
		*mapArg = ""
	}
	var mapURL domain.MapURL
	if strings.TrimSpace(*mapArg) != "" {
		var err error
		mapURL, err = domain.MapURLFrom(*mapArg)
		if err != nil {
			return err
		}
	}
	var ws domain.WorkspaceName
	var wsDir string
	if *mapArg != "" || *wsArg != "" { // neither flag: Workspace-agnostic install
		if ws, wsDir, err = installWorkspace(*wsArg, *nameArg, home); err != nil {
			return err
		}
	}
	var only []string
	for _, k := range strings.Split(*harnessArg, ",") {
		if k = strings.TrimSpace(k); k != "" {
			only = append(only, k)
		}
	}
	written, kept, err := harness.Install(home, harness.MapConfig{MapURL: mapURL, Workspace: ws, WorkspaceDir: wsDir}, only)
	if err != nil {
		return err
	}
	for _, f := range kept {
		fmt.Fprintln(stdout, "kept", f, "(Workspace-specific)")
	}
	if len(written) == 0 && len(kept) == 0 {
		return errNoHarness{home}
	}
	for _, f := range written {
		fmt.Fprintln(stdout, "wrote", f)
	}
	log.Info("install completed", "map", mapURL, "workspace", ws, "files", len(written))
	return nil
}

// installWorkspace resolves --workspace as either a Workspace name, using the shared
// ~/.atlas/<name>/<name> default, or an absolute/~ path to a Workspace folder elsewhere.
// Relative paths are rejected because an installed skill must not depend on the caller's cwd.
func installWorkspace(arg, name, home string) (domain.WorkspaceName, string, error) {
	if !strings.Contains(arg, "/") {
		if name != "" {
			return "", "", fmt.Errorf("--name only applies when --workspace is a path: %q already is the name", arg)
		}
		ws, err := domain.WorkspaceNameFrom(arg)
		if err != nil {
			return "", "", err
		}
		return ws, domain.DefaultWorkspaceDir(home, ws), nil
	}
	var dir string
	switch {
	case arg == "~" || strings.HasPrefix(arg, "~/"):
		dir = filepath.Join(home, strings.TrimPrefix(arg, "~/"))
	case filepath.IsAbs(arg):
		dir = arg
	default:
		return "", "", fmt.Errorf("invalid workspace path %q: use a Workspace name, an absolute path, or ~/path", arg)
	}
	dir, err := filepath.Abs(filepath.Clean(dir))
	if err != nil {
		return "", "", err
	}
	if name == "" {
		name = filepath.Base(dir)
		// The folder of an in-Repository Map names a place, not the Workspace: use the host repository's.
		if name == "atlas" || name == ".atlas" {
			name = filepath.Base(filepath.Dir(dir))
		}
	}
	ws, err := domain.WorkspaceNameFrom(name)
	if err != nil {
		return "", "", err
	}
	return ws, dir, nil
}
