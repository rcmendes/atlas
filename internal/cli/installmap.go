package cli

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/config"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/maprepo"
)

// registryEntry is one Workspace in ~/.atlas/workspaces.yaml: the Map home (git URL or local
// folder), the folder of the Map inside it, and the Repository remotes the skill matches
// the current Repository's origin against.
type registryEntry struct {
	Name         string   `yaml:"name"`
	Home         string   `yaml:"home"`
	Path         string   `yaml:"path"`
	Repositories []string `yaml:"repositories"`
}

// registerMap implements `atlas install --map <url|dir> [--path <folder>]`: it reads the Map's
// workspace.yaml (cloning or pulling a URL home into ~/.atlas/<name>/) and records the
// Workspace in ~/.atlas/workspaces.yaml, replacing any entry of the same name.
func registerMap(home, mapArg, pathArg string) (registryEntry, error) {
	mapArg = strings.TrimSpace(mapArg)
	local := filepath.IsAbs(mapArg)
	if !local {
		if _, err := domain.MapURLFrom(mapArg); err != nil {
			return registryEntry{}, fmt.Errorf("--map must be a git URL or an absolute folder: %w", err)
		}
	}
	trimmed := strings.TrimSuffix(strings.TrimSuffix(mapArg, "/"), ".git")
	base := trimmed[strings.LastIndexAny(trimmed, "/:")+1:]
	// A visible --path folder usually is the Workspace's name (for example "work" in a
	// multi-Workspace Map home). A hidden folder such as ".atlas" is instead the in-Repository
	// Map location, so the Workspace keeps the host repository's base name.
	workspaceNameSource, p := base, pathArg
	if pathArg != "" && !strings.HasPrefix(path.Base(pathArg), ".") {
		workspaceNameSource = path.Base(pathArg)
	}
	name, err := domain.WorkspaceNameFrom(workspaceNameSource)
	if err != nil {
		return registryEntry{}, err
	}
	dir := mapArg
	if !local {
		dir = filepath.Join(home, ".atlas", string(name))
		if err := maprepo.Sync(mapArg, dir); err != nil {
			return registryEntry{}, err
		}
	}
	if p == "" {
		// A dedicated Map repository is the Workspace folder itself: the Map sits at its
		// root. --path stays for homes that genuinely hold several Workspace folders.
		p = "."
	}
	if filepath.IsAbs(p) || strings.HasPrefix(path.Clean(p), "..") {
		return registryEntry{}, fmt.Errorf("--path %q must be a folder inside the Map home", p)
	}
	cfg, err := config.Load(filepath.Join(dir, p))
	if err != nil {
		return registryEntry{}, err
	}
	e := registryEntry{Name: string(name), Home: mapArg, Path: path.Clean(p), Repositories: cfg.RemoteURLs}
	file := filepath.Join(home, ".atlas", "workspaces.yaml")
	var reg struct {
		Workspaces []registryEntry `yaml:"workspaces"`
	}
	if raw, err := os.ReadFile(file); err == nil {
		if err := yaml.Unmarshal(raw, &reg); err != nil {
			return registryEntry{}, fmt.Errorf("invalid %s: %w", file, err)
		}
	}
	replaced := false
	for i := range reg.Workspaces {
		if reg.Workspaces[i].Name == e.Name {
			reg.Workspaces[i], replaced = e, true
		}
	}
	if !replaced {
		reg.Workspaces = append(reg.Workspaces, e)
	}
	out, err := yaml.Marshal(reg)
	if err != nil {
		return registryEntry{}, err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return registryEntry{}, err
	}
	return e, os.WriteFile(file, out, 0o644)
}
