package pub

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

// Extractor reads pubspec.yaml files: a Flutter app (flutter SDK dependency plus lib/main.dart) is an App unit,
// any other package is a Library unit. SDK dependencies (flutter, flutter_test) are skipped.
// The pub package name is reported as a provided package Interface.
// shortcut: dev_dependencies and dependency_overrides are ignored; add when Impact analysis needs them.
type Extractor struct{}

func (Extractor) Name() string       { return "pub" }
func (Extractor) Stage() ports.Stage { return ports.Structure }

type pubspec struct {
	Name         string         `yaml:"name"`
	Dependencies map[string]any `yaml:"dependencies"`
}

func (Extractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	var facts []domain.UnitFact
	for _, file := range v.Files() {
		if path.Base(file) != "pubspec.yaml" || ports.Vendored(file) {
			continue
		}
		raw, _ := v.Read(file)
		var p pubspec
		if err := yaml.Unmarshal(raw, &p); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		dir := strings.TrimSuffix(path.Dir(file), ".")
		key, err := domain.UnitKeyOf(v.Name(), dir)
		if err != nil {
			return nil, err
		}
		s := ports.Source(v, "pub", file)
		name := p.Name
		if name == "" {
			name = path.Base(dir)
			if dir == "" {
				name = v.Name().Folder()
			}
		}
		kind := domain.Library
		if _, ok := p.Dependencies["flutter"]; ok {
			if _, main := v.Read(path.Join(dir, "lib/main.dart")); main {
				kind = domain.App
			}
		}
		names := make([]string, 0, len(p.Dependencies))
		for n := range p.Dependencies {
			names = append(names, n)
		}
		sort.Strings(names)
		var deps []domain.Dependency
		for _, n := range names {
			if d, ok := dependency(n, p.Dependencies[n]); ok {
				d.Source = s
				deps = append(deps, d)
			}
		}
		var provides []domain.Interface
		if p.Name != "" {
			provides = []domain.Interface{{Kind: domain.Package, Name: p.Name, Provenance: domain.Extracted, Source: s}}
		}
		facts = append(facts, domain.UnitFact{
			UnitKey: key, Path: dir, DisplayName: name, Kind: kind, Provenance: domain.Extracted, Source: s, Dependencies: deps, Provides: provides,
		})
	}
	return facts, nil
}

// dependency reads one pubspec dependency entry; it reports false for SDK dependencies.
func dependency(name string, spec any) (domain.Dependency, bool) {
	d := domain.Dependency{Name: name, Kind: domain.RegistryDependency}
	switch s := spec.(type) {
	case nil:
	case string:
		d.Pin = s
	case map[string]any:
		if _, sdk := s["sdk"]; sdk {
			return d, false
		}
		switch g := s["git"].(type) {
		case string:
			d.Kind, d.GitURL = domain.GitDependency, g
		case map[string]any:
			d.Kind = domain.GitDependency
			d.GitURL, _ = g["url"].(string)
			d.Pin, _ = g["ref"].(string)
		}
		if _, ok := s["path"].(string); ok && d.Kind != domain.GitDependency {
			d.Kind = domain.PathDependency
		}
		if v, ok := s["version"].(string); ok && d.Pin == "" {
			d.Pin = v
		}
	}
	return d, true
}
