package cargo

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// Extractor reads Cargo.toml files: a package or workspace root is a Unit, workspace members are its Components.
// Every crate name is reported as a provided package Interface.
// shortcut: member patterns support only single-segment `*` (no `**`); when that bites, use a glob library.
type Extractor struct{}

func (Extractor) Name() string       { return "cargo" }
func (Extractor) Stage() ports.Stage { return ports.Structure }

type manifest struct {
	Package   struct{ Name string } `toml:"package"`
	Workspace *struct {
		Members      []string       `toml:"members"`
		Exclude      []string       `toml:"exclude"`
		Dependencies map[string]any `toml:"dependencies"`
	} `toml:"workspace"`
	Dependencies      map[string]any `toml:"dependencies"`
	BuildDependencies map[string]any `toml:"build-dependencies"`
}

type parsed struct {
	dir, file string
	m         manifest
}

func (r parsed) hasMember(dir string) bool {
	if r.m.Workspace == nil || r.dir == dir {
		return false
	}
	match := func(patterns []string) bool {
		for _, p := range patterns {
			if ok, _ := path.Match(path.Join(r.dir, p), dir); ok {
				return true
			}
		}
		return false
	}
	return match(r.m.Workspace.Members) && !match(r.m.Workspace.Exclude)
}

func (Extractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	var all []parsed
	for _, file := range v.Files() {
		if path.Base(file) != "Cargo.toml" || ports.Vendored(file) {
			continue
		}
		raw, _ := v.Read(file)
		p := parsed{dir: strings.TrimSuffix(path.Dir(file), "."), file: file}
		if err := toml.Unmarshal(raw, &p.m); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		all = append(all, p)
	}
	root := map[string]parsed{} // member dir -> its workspace root
	for _, p := range all {
		for _, r := range all {
			if r.hasMember(p.dir) {
				root[p.dir] = r
				break
			}
		}
	}
	units := map[string]*domain.UnitFact{}
	var order []string
	for _, p := range all {
		if _, member := root[p.dir]; member || (p.m.Package.Name == "" && p.m.Workspace == nil) {
			continue
		}
		key, err := domain.UnitKeyOf(v.Name(), p.dir)
		if err != nil {
			return nil, err
		}
		name := p.m.Package.Name
		if name == "" {
			name = path.Base(p.dir)
			if p.dir == "" {
				name = v.Name().Folder()
			}
		}
		kind := domain.Library
		if _, ok := v.Read(path.Join(p.dir, "src/main.rs")); ok {
			kind = domain.Tool
		}
		units[p.dir] = &domain.UnitFact{
			UnitKey: key, Path: p.dir, DisplayName: name, Kind: kind, Provenance: domain.Extracted,
			Source: ports.Source(v, "cargo", p.file),
		}
		order = append(order, p.dir)
	}
	for _, p := range all {
		unitDir, wsDeps := p.dir, map[string]any(nil)
		if r, member := root[p.dir]; member {
			unitDir, wsDeps = r.dir, r.m.Workspace.Dependencies
		} else if p.m.Workspace != nil {
			wsDeps = p.m.Workspace.Dependencies
		}
		u := units[unitDir]
		if u == nil {
			continue
		}
		var comp domain.ComponentKey
		if unitDir != p.dir {
			if p.m.Package.Name == "" {
				continue
			}
			rel := strings.TrimPrefix(strings.TrimPrefix(p.dir, unitDir), "/")
			ck, err := domain.ComponentKeyOf(u.UnitKey, rel)
			if err != nil {
				return nil, err
			}
			comp = ck
			u.Components = append(u.Components, domain.Component{
				Key: ck, Path: rel, DisplayName: p.m.Package.Name, Provenance: domain.Extracted, Source: ports.Source(v, "cargo", p.file),
			})
		}
		provide(u, p.m.Package.Name, ports.Source(v, "cargo", p.file))
		for _, deps := range []map[string]any{p.m.Dependencies, p.m.BuildDependencies} {
			names := make([]string, 0, len(deps))
			for n := range deps {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, n := range names {
				d := dependency(n, deps[n], wsDeps)
				d.Component, d.Source = comp, ports.Source(v, "cargo", p.file)
				u.Dependencies = append(u.Dependencies, d)
			}
		}
	}
	facts := make([]domain.UnitFact, 0, len(order))
	for _, dir := range order {
		facts = append(facts, *units[dir])
	}
	return facts, nil
}

// provide records a crate name as a published-package Interface the Unit provides; empty and repeated names are skipped.
func provide(u *domain.UnitFact, name string, src domain.Source) {
	if name == "" {
		return
	}
	for _, in := range u.Provides {
		if in.Name == name {
			return
		}
	}
	u.Provides = append(u.Provides, domain.Interface{Kind: domain.Package, Name: name, Provenance: domain.Extracted, Source: src})
}

// dependency reads one Cargo dependency entry; `workspace = true` is resolved from the root's [workspace.dependencies].
func dependency(key string, spec any, wsDeps map[string]any) domain.Dependency {
	t, _ := spec.(map[string]any)
	if w, _ := t["workspace"].(bool); w {
		spec = wsDeps[key]
		t, _ = spec.(map[string]any)
	}
	str := func(k string) string { s, _ := t[k].(string); return s }
	d := domain.Dependency{Name: key, Kind: domain.RegistryDependency}
	if v, ok := spec.(string); ok {
		d.Pin = v
		return d
	}
	if p := str("package"); p != "" {
		d.Name = p
	}
	switch {
	case str("git") != "":
		d.Kind, d.GitURL = domain.GitDependency, str("git")
	case str("path") != "":
		d.Kind = domain.PathDependency
		return d
	}
	for _, k := range []string{"tag", "rev", "version", "branch"} {
		if d.Pin = str(k); d.Pin != "" {
			break
		}
	}
	return d
}
