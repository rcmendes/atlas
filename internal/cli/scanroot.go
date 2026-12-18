package cli

import (
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rcmendes/atlas/internal/config"
	"github.com/rcmendes/atlas/internal/domain"
)

// loadWorkspace reads workspace.yaml from ws and refuses an In-Repository Map whose host Repository is not a Core
// Repository, as Unit keys are made from the remote names of Core Repositories.
func loadWorkspace(ws string) (config.Workspace, error) {
	cfg, err := config.Load(ws)
	if err != nil {
		return cfg, err
	}
	return cfg, checkMapHost(ws, cfg)
}

// checkMapHost refuses ws when it is the .atlas folder of a Repository whose origin is not a Core Repository. A
// host with no readable origin is left to the scan to report.
func checkMapHost(ws string, cfg config.Workspace) error {
	abs, err := filepath.Abs(ws)
	if err != nil {
		return err
	}
	top, err := scanGit(abs, "rev-parse", "--show-toplevel")
	if err != nil || top == "" || !sameFolder(filepath.Join(top, ".atlas"), abs) {
		return nil
	}
	remote, err := scanGit(top, "remote", "get-url", "origin")
	if err != nil || remote == "" || isCoreRemote(cfg, remote) {
		return nil
	}
	return fmt.Errorf("invalid workspace.yaml: the In-Repository Map's host Repository %s is not a Core Repository of any Workspace profile; add its remote under a profile's core", remoteIdentity(remote))
}

// isCoreRemote reports whether remote, in its SSH or HTTPS spelling, is the remote of a Core Repository.
func isCoreRemote(cfg config.Workspace, remote string) bool {
	id := remoteIdentity(remote)
	return slices.ContainsFunc(cfg.RemoteURLs, func(u string) bool { return remoteIdentity(u) == id })
}

// inferScanRoot finds the parent folder of the Repository that hosts an in-Repository Map.
// The host is identified by its origin remote because that remote is what workspace.yaml
// entries and Unit keys are made from.
func inferScanRoot(ws string) (string, error) {
	cfg, err := loadWorkspace(ws)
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
	if isCoreRemote(cfg, remote) {
		return filepath.Dir(top), nil
	}
	if !slices.Contains(cfg.Repositories, name) {
		return "", fmt.Errorf("cannot infer --root: %s is %s by its origin remote, but workspace.yaml does not list that Repository; add its remote to repositories or pass --root <dir>", top, name)
	}
	return "", fmt.Errorf("cannot infer --root: workspace.yaml lists %s, but its remote does not match origin %s; correct the repositories entry or pass --root <dir>", name, remote)
}

// remoteIdentity canonicalises a git remote enough to compare the same repository across
// SSH and HTTPS spellings while still distinguishing the same owner/name on different hosts.
func remoteIdentity(raw string) string {
	s := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(raw), ".git"), "/")
	if u, err := url.Parse(s); err == nil && u.Scheme != "" && u.Host != "" {
		return strings.ToLower(u.Host) + "/" + strings.Trim(u.Path, "/")
	}
	if colon := strings.Index(s, ":"); colon > 0 && !strings.Contains(s[:colon], "/") {
		host := s[:colon]
		if at := strings.LastIndex(host, "@"); at >= 0 {
			host = host[at+1:]
		}
		return strings.ToLower(host) + "/" + strings.Trim(s[colon+1:], "/")
	}
	return s
}

func scanGit(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}
