package cli

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/apoema/atlas/internal/config"
	"github.com/apoema/atlas/internal/domain"
)

// inferScanRoot finds the parent folder of the Repository that hosts an in-Repository Map.
// The host is identified by its origin remote because that remote is what workspace.yaml
// entries and Unit keys are made from.
func inferScanRoot(ws string) (string, error) {
	cfg, err := config.Load(ws)
	if err != nil {
		return "", err
	}
	top, err := scanGit(ws, "rev-parse", "--show-toplevel")
	if err != nil || top == "" {
		return "", fmt.Errorf("--root is required: %s is not inside a git repository; pass --root <dir> or put the Workspace folder inside a Repository listed in workspace.yaml", ws)
	}
	remote, err := scanGit(top, "remote", "get-url", "origin")
	if err != nil || remote == "" {
		return "", fmt.Errorf("cannot infer --root: %s has no origin remote; add the origin remote listed in workspace.yaml (Unit keys need the remote name), or pass --root <dir>", top)
	}
	name, err := domain.RepositoryNameOfRemote(remote)
	if err != nil {
		return "", fmt.Errorf("cannot infer --root: %s", err)
	}
	if !slices.Contains(cfg.Repositories, name) {
		return "", fmt.Errorf("cannot infer --root: %s is %s by its origin remote, but workspace.yaml does not list that Repository; add its remote to repositories or pass --root <dir>", top, name)
	}
	return filepath.Dir(top), nil
}

func scanGit(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}
