package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/maprepo"
	"github.com/rcmendes/atlas/internal/scan"
)

// clone implements `atlas clone [<workspace>] [--root <dir>] [--profile <name>]`: it clones every Core Repository
// missing from the clone folder this machine records for the Workspace, or only one profile's. It never touches a
// clone that exists (ADR-0019), and keeps going when one Repository fails.
func clone(args []string, stdout io.Writer, log *slog.Logger) error {
	root, urls, err := cloneSetup("clone", args, stdout)
	if err != nil {
		return err
	}
	return cloneMissing("clone", root, urls, log)
}

// cloneSetup parses clone's and sync's shared arguments and returns the clone folder and the remote URLs of the
// Core Repositories they work on.
func cloneSetup(command string, args []string, stdout io.Writer) (root string, urls []string, err error) {
	var profile, rootArg string
	fs, ws, err := parseFlags(command, args, func(fs *flag.FlagSet) {
		fs.StringVar(&rootArg, "root", "", "folder to clone into, recorded for this Workspace on this machine (default: the recorded one)")
		fs.StringVar(&profile, "profile", "", "clone only this Workspace profile's Core Repositories")
	})
	if err != nil || fs.NArg() > 0 {
		return "", nil, orUsage(err)
	}
	cfg, err := loadWorkspace(ws)
	if err != nil {
		return "", nil, err
	}
	urls = cfg.RemoteURLs
	if profile != "" {
		p, ok := cfg.WorkspaceProfile(profile)
		if !ok {
			return "", nil, unknownProfile(cfg, profile)
		}
		urls = p.RemoteURLs
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	root, err = cloneRoot(home, ws, rootArg, stdout)
	return root, urls, err
}

// cloneRoot is the clone folder: rootArg, which is then recorded in the Workspace list (replacing an earlier one,
// which it says), else the folder already recorded there.
func cloneRoot(home, ws, rootArg string, stdout io.Writer) (string, error) {
	if rootArg == "" {
		if root := listedRoot(home, ws); root != "" {
			return root, nil
		}
		return "", errors.New("no clone folder is recorded for this Workspace on this machine; pass --root <dir> once to record it")
	}
	root, err := filepath.Abs(rootArg)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	reg, err := readRegistry(home)
	if err != nil {
		return "", err
	}
	e, listed := registryEntry{Home: ws, Path: "."}, false
	for _, old := range reg.Workspaces {
		if sameFolder(old.mapFolder(home), ws) {
			e, listed = old, true
			break
		}
	}
	if !listed {
		if filepath.Base(ws) == ".atlas" { // an In-Repository Map read in place
			e.Home, e.Path = filepath.Dir(ws), ".atlas"
		}
		name, err := domain.WorkspaceNameFrom(filepath.Base(e.Home))
		if err != nil {
			return "", err
		}
		e.Name = string(name)
	}
	if e.Root != "" && !sameFolder(e.Root, root) {
		fmt.Fprintf(stdout, "the clone folder of %s is now %s (was %s)\n", e.Name, root, e.Root)
	}
	e.Root = root
	return root, recordWorkspace(home, e, ws, e.Home)
}

// cloneMissing clones each of urls that no clone directly under root has as its origin, logging one line per
// Repository. A failure is named and the rest go on; any failure makes the returned error, which names command.
func cloneMissing(command, root string, urls []string, log *slog.Logger) error {
	present := map[string]bool{}
	clones, err := listClones(root)
	if err != nil {
		return err
	}
	for _, c := range clones {
		if c.Origin != "" {
			present[domain.RemoteIdentity(c.Origin)] = true
		}
	}
	var failed []string
	fail := func(name, reason string) {
		log.Error("clone", "repository", name, "result", "failed", "reason", reason)
		failed = append(failed, name+" ("+reason+")")
	}
	for _, url := range urls {
		url = strings.TrimSpace(url)
		n, err := domain.RepositoryNameOfRemote(url)
		if err != nil {
			fail(url, err.Error())
			continue
		}
		if present[domain.RemoteIdentity(url)] {
			log.Info("clone", "repository", n, "result", "already present")
			continue
		}
		// The folder is one path segment, so the clone lands directly inside root and nowhere else.
		folder := n.Folder()
		if folder == "" || folder == "." || folder == ".." || strings.ContainsAny(folder, `/\`) {
			fail(string(n), fmt.Sprintf("its folder name %q would resolve outside the clone folder", folder))
			continue
		}
		target := filepath.Join(root, folder)
		if _, err := os.Lstat(target); err == nil {
			fail(string(n), target+" exists and is not a clone of this Repository; it was left untouched")
			continue
		}
		if err := maprepo.Clone(url, target); err != nil {
			fail(string(n), err.Error())
			continue
		}
		log.Info("clone", "repository", n, "result", "cloned", "folder", target)
	}
	if len(failed) > 0 {
		return fmt.Errorf("atlas %s: %d of %d Repositories failed: %s", command, len(failed), len(urls), strings.Join(failed, "; "))
	}
	return nil
}

// clonesByOrigin maps the origin identity (domain.RemoteIdentity) of each clone directly under root to its folder
// path. As in scan, the first clone in folder order wins. This is the one way Atlas finds a Core Repository's clone:
// by origin, never by folder name. An unreadable root gives an empty map.
func clonesByOrigin(root string) map[string]string {
	dirs := map[string]string{}
	clones, err := listClones(root)
	if err != nil {
		return dirs
	}
	for _, c := range clones {
		id := domain.RemoteIdentity(c.Origin)
		if _, taken := dirs[id]; c.Origin != "" && !taken {
			dirs[id] = filepath.Join(root, c.Folder)
		}
	}
	return dirs
}

// listClones returns the git clones directly under root, in folder order, each with its origin remote ("" when
// it has none).
func listClones(root string) ([]scan.Clone, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var clones []scan.Clone
	for _, d := range entries {
		dir := filepath.Join(root, d.Name())
		if !fileExists(filepath.Join(dir, ".git")) {
			continue
		}
		// A clone with no readable origin is still a clone; it matches no Core Repository.
		origin, err := scanGit(dir, "remote", "get-url", "origin")
		if err != nil {
			origin = ""
		}
		clones = append(clones, scan.Clone{Folder: d.Name(), Origin: origin})
	}
	return clones, nil
}
