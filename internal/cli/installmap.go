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

// registryEntry is one Workspace in the Workspace list (~/.atlas/workspaces.yaml): the Map
// home (git URL or local folder), the Map folder inside it, the Repository remotes the skill
// matches the current Repository's origin against, and, when this machine scans it, the
// folder holding its clones.
type registryEntry struct {
	Name         string   `yaml:"name"`
	Home         string   `yaml:"home"`
	Path         string   `yaml:"path"`
	Repositories []string `yaml:"repositories"`
	Root         string   `yaml:"root,omitempty"`
}

type registry struct {
	Workspaces []registryEntry `yaml:"workspaces"`
}

func registryFile(home string) string { return filepath.Join(home, ".atlas", "workspaces.yaml") }

// readRegistry reads the Workspace list; a missing file is an empty list.
func readRegistry(home string) (registry, error) {
	var reg registry
	raw, err := os.ReadFile(registryFile(home))
	if os.IsNotExist(err) {
		return reg, nil
	}
	if err != nil {
		return reg, err
	}
	if err := yaml.Unmarshal(raw, &reg); err != nil {
		return reg, fmt.Errorf("invalid %s: %w", registryFile(home), err)
	}
	return reg, nil
}

func (r registry) write(home string) error {
	out, err := yaml.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(registryFile(home)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(registryFile(home), out, 0o644)
}

// remoteHome is how the Workspace list records a remote the Map was published to. A remote
// that is a local folder (a shared filesystem) becomes a file://localhost URL: an absolute
// folder home means a local-only Map read in place, while a remote must be cloned and pulled.
func remoteHome(url string) string {
	if filepath.IsAbs(url) {
		return "file://localhost" + filepath.ToSlash(url)
	}
	return url
}

// sameHome compares two Map homes: equal folders, or the same remote in any spelling,
// including a local-folder remote written as a path, file:///path or file://localhost/path.
func sameHome(a, b string) bool {
	a, b = strings.TrimPrefix(a, "file://localhost"), strings.TrimPrefix(b, "file://localhost")
	a, b = strings.TrimPrefix(a, "file://"), strings.TrimPrefix(b, "file://")
	if filepath.IsAbs(a) && filepath.IsAbs(b) {
		return sameFolder(a, b)
	}
	return a == b || remoteIdentity(a) == remoteIdentity(b)
}

// claim checks that name is free for a Map at one of homes (the same Map can be listed by its
// folder or by the remote it publishes to). A name listed for another Map home is refused.
func (r registry) claim(name string, homes ...string) error {
	for _, e := range r.Workspaces {
		if e.Name != name {
			continue
		}
		for _, h := range homes {
			if h != "" && sameHome(e.Home, h) {
				return nil
			}
		}
		return fmt.Errorf("the Workspace name %q is already listed for the Map home %s in %s; choose another with --name", name, e.Home, "~/.atlas/workspaces.yaml")
	}
	return nil
}

// put adds e, or replaces the entry of the same name. Callers check the name with claim first.
func (r *registry) put(e registryEntry) {
	for i := range r.Workspaces {
		if r.Workspaces[i].Name == e.Name {
			r.Workspaces[i] = e
			return
		}
	}
	r.Workspaces = append(r.Workspaces, e)
}

// mapFolder is where this machine reads the entry's Map folder: in place for a folder home,
// in the host clone under root for an In-Repository Map scanned here, else in the clone the
// skill keeps under ~/.atlas/<name>.
func (e registryEntry) mapFolder(home string) string {
	if filepath.IsAbs(e.Home) {
		return filepath.Join(e.Home, filepath.FromSlash(e.Path))
	}
	if e.Root != "" && e.Path != "." {
		if n, err := domain.RepositoryNameOfRemote(e.Home); err == nil {
			return filepath.Join(e.Root, n.Folder(), filepath.FromSlash(e.Path))
		}
	}
	return filepath.Join(home, ".atlas", e.Name, filepath.FromSlash(e.Path))
}

// recordWorkspace lists the Workspace whose Map folder is ws, reading its Repositories from
// workspace.yaml. homes are the spellings of the same Map home that may already be listed.
func recordWorkspace(home string, e registryEntry, ws string, homes ...string) error {
	cfg, err := config.Load(ws)
	if err != nil {
		return err
	}
	reg, err := readRegistry(home)
	if err != nil {
		return err
	}
	if err := reg.claim(e.Name, append(homes, e.Home)...); err != nil {
		return err
	}
	e.Repositories = cfg.RemoteURLs
	for _, old := range reg.Workspaces {
		if old.Name == e.Name && e.Root == "" {
			e.Root = old.Root // registering a home again must not forget where this machine scans it
		}
	}
	reg.put(e)
	return reg.write(home)
}

// rehome points the entry listed for the Map home dir at the home to (a published remote, or
// the folder a Map moved to), and reports whether an entry was changed.
func rehome(home, dir, to string) (bool, error) {
	reg, err := readRegistry(home)
	if err != nil {
		return false, err
	}
	for i := range reg.Workspaces {
		if sameHome(reg.Workspaces[i].Home, dir) {
			reg.Workspaces[i].Home = to
			return true, reg.write(home)
		}
	}
	return false, nil
}

// listedRoot is the scan root the Workspace list records for the Map folder ws, or "".
func listedRoot(home, ws string) string {
	reg, err := readRegistry(home)
	if err != nil {
		return ""
	}
	for _, e := range reg.Workspaces {
		if e.Root != "" && sameFolder(e.mapFolder(home), ws) {
			return e.Root
		}
	}
	return ""
}

// registerMap implements `atlas install --map <url|dir> [--path <folder>] [--name <name>]`: it
// reads the Map's workspace.yaml (cloning or pulling a URL home into ~/.atlas/<name>/) and
// records the Workspace in the Workspace list.
func registerMap(home, mapArg, pathArg, nameArg string) (registryEntry, error) {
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
	name, err := domain.WorkspaceNameFrom(firstNonEmpty(nameArg, workspaceNameSource))
	if err != nil {
		return registryEntry{}, err
	}
	reg, err := readRegistry(home)
	if err != nil {
		return registryEntry{}, err
	}
	if err := reg.claim(string(name), mapArg); err != nil {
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
		// A dedicated Map repository is the Map folder itself: the Map sits at its root.
		p = "."
	}
	if filepath.IsAbs(p) || strings.HasPrefix(path.Clean(p), "..") {
		return registryEntry{}, fmt.Errorf("--path %q must be a folder inside the Map home", p)
	}
	e := registryEntry{Name: string(name), Home: mapArg, Path: path.Clean(p)}
	return e, recordWorkspace(home, e, filepath.Join(dir, p))
}
