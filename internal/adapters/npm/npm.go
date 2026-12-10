package npm

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// Extractor reads package.json files (Node and Bun share the format): a package or workspace root is a Unit,
// workspace members are its Components. Every package name is reported as a provided package Interface.
// shortcut: workspace patterns support only single-segment `*` and `!` excludes (no `**`); when that bites, use a glob library.
type Extractor struct{}

func (Extractor) Name() string       { return "npm" }
func (Extractor) Stage() ports.Stage { return ports.Structure }

type manifest struct {
	Name       string `json:"name"`
	Bin        any    `json:"bin"`
	Workspaces any    `json:"workspaces"` // []string, or {"packages": []string}
}

type parsed struct {
	dir, file string
	m         manifest
	deps      []map[string]string
}

func (p *parsed) patterns() []string {
	var raw []any
	switch w := p.m.Workspaces.(type) {
	case []any:
		raw = w
	case map[string]any:
		raw, _ = w["packages"].([]any)
	}
	var out []string
	for _, r := range raw {
		if s, ok := r.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (p *parsed) hasMember(dir string) bool {
	if p.dir == dir {
		return false
	}
	member := false
	for _, pat := range p.patterns() {
		neg := strings.HasPrefix(pat, "!")
		pat = strings.TrimPrefix(pat, "!")
		if ok, _ := path.Match(path.Join(p.dir, strings.TrimPrefix(pat, "./")), dir); ok {
			member = !neg
		}
	}
	return member
}

func parse(v ports.RepositoryView, file string) (*parsed, error) {
	raw, _ := v.Read(file)
	p := &parsed{dir: strings.TrimSuffix(path.Dir(file), "."), file: file}
	if err := json.Unmarshal(raw, &p.m); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var rawSections struct {
		D   map[string]string `json:"dependencies"`
		Dev map[string]string `json:"devDependencies"`
		Opt map[string]string `json:"optionalDependencies"`
	}
	if err := json.Unmarshal(raw, &rawSections); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	p.deps = []map[string]string{rawSections.D, rawSections.Dev, rawSections.Opt}
	return p, nil
}

func (Extractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	var all []*parsed
	for _, file := range v.Files() {
		if path.Base(file) != "package.json" || ports.Vendored(file) {
			continue
		}
		// A package.json that fronts a Tauri app (tauri.conf.json beside it or in src-tauri/) is the App's
		// frontend wrapper, not a Library of its own; the tauri Extractor states the Unit.
		dir := strings.TrimSuffix(path.Dir(file), ".")
		if _, ok := v.Read(path.Join(dir, "tauri.conf.json")); ok {
			continue
		}
		if _, ok := v.Read(path.Join(dir, "src-tauri", "tauri.conf.json")); ok {
			continue
		}
		p, err := parse(v, file)
		if err != nil {
			return nil, err
		}
		all = append(all, p)
	}
	root := map[string]*parsed{} // member dir -> its workspace root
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
		if _, member := root[p.dir]; member || (p.m.Name == "" && p.m.Workspaces == nil) {
			continue
		}
		key, err := domain.UnitKeyOf(v.Name(), p.dir)
		if err != nil {
			return nil, err
		}
		name := p.m.Name
		if name == "" {
			name = path.Base(p.dir)
			if p.dir == "" {
				name = v.Name().Folder()
			}
		}
		kind := domain.Library
		if p.m.Bin != nil {
			kind = domain.Tool
		}
		units[p.dir] = &domain.UnitFact{
			UnitKey: key, Path: p.dir, DisplayName: name, Kind: kind, Provenance: domain.Extracted,
			Source: ports.Source(v, "npm", p.file),
		}
		order = append(order, p.dir)
	}
	for _, p := range all {
		unitDir := p.dir
		if r, member := root[p.dir]; member {
			unitDir = r.dir
		}
		u := units[unitDir]
		if u == nil {
			continue
		}
		var comp domain.ComponentKey
		if unitDir != p.dir {
			if p.m.Name == "" {
				continue
			}
			rel := strings.TrimPrefix(strings.TrimPrefix(p.dir, unitDir), "/")
			ck, err := domain.ComponentKeyOf(u.UnitKey, rel)
			if err != nil {
				return nil, err
			}
			comp = ck
			u.Components = append(u.Components, domain.Component{
				Key: ck, Path: rel, DisplayName: p.m.Name, Provenance: domain.Extracted, Source: ports.Source(v, "npm", p.file),
			})
		}
		provide(u, p.m.Name, ports.Source(v, "npm", p.file))
		for _, deps := range p.deps {
			names := make([]string, 0, len(deps))
			for n := range deps {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, n := range names {
				d := dependency(n, deps[n])
				d.Component, d.Source = comp, ports.Source(v, "npm", p.file)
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

// provide records a package.json name as a published-package Interface the Unit provides; empty and repeated names are skipped.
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

var (
	gitURLRe   = regexp.MustCompile(`^(?:git\+)?(?:ssh|https?|git)://|^git@[^:]+:`)
	hostedRe   = regexp.MustCompile(`^(?:(?:github|gitlab|bitbucket):)?([\w.-]+/[\w.-]+)(?:#(.+))?$`)
	hostedHost = map[string]string{"github": "github.com", "gitlab": "gitlab.com", "bitbucket": "bitbucket.org"}
)

// dependency reads one package.json dependency entry: git URLs and GitHub shorthands are git dependencies with the
// ref as Pin, `workspace:`/`file:`/`link:` are path dependencies, `npm:real@range` aliases keep the real name.
func dependency(name, spec string) domain.Dependency {
	d := domain.Dependency{Name: name, Kind: domain.RegistryDependency, Pin: spec}
	switch {
	case strings.HasPrefix(spec, "workspace:"), strings.HasPrefix(spec, "file:"), strings.HasPrefix(spec, "link:"):
		return domain.Dependency{Name: name, Kind: domain.PathDependency}
	case strings.HasPrefix(spec, "npm:"):
		real := strings.TrimPrefix(spec, "npm:")
		if i := strings.LastIndex(real, "@"); i > 0 {
			d.Name, d.Pin = real[:i], real[i+1:]
		} else {
			d.Name, d.Pin = real, ""
		}
	case gitURLRe.MatchString(spec):
		url, ref, _ := strings.Cut(spec, "#")
		d.Kind, d.GitURL, d.Pin = domain.GitDependency, strings.TrimPrefix(url, "git+"), strings.TrimPrefix(ref, "semver:")
	default:
		if m := hostedRe.FindStringSubmatch(spec); m != nil {
			host := "github.com"
			if prefix, _, ok := strings.Cut(spec, ":"); ok {
				host = hostedHost[prefix]
			}
			d.Kind, d.GitURL, d.Pin = domain.GitDependency, "https://"+host+"/"+m[1], m[2]
		}
	}
	return d
}
