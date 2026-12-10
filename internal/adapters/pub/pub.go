package pub

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// Extractor reads pubspec.yaml files: a Flutter app (flutter SDK dependency plus lib/main.dart) is an App unit,
// any other package is a Library unit. SDK dependencies (flutter, flutter_test) are skipped.
// The pub package name is reported as a provided package Interface.
// shortcut: dev_dependencies and dependency_overrides are ignored; add when Impact analysis needs them.
type Extractor struct{}

func (Extractor) Name() string       { return "pub" }
func (Extractor) Stage() ports.Stage { return ports.Structure }

type pubspec struct {
	Name            string         `yaml:"name"`
	Dependencies    map[string]any `yaml:"dependencies"`
	DevDependencies map[string]any `yaml:"dev_dependencies"`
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

// NativeAssetsExtractor reads Dart native-assets build hooks. When a Flutter App uses
// native_toolchain_rust and its hook names a Cargo manifest inside the Repository, the App bundles
// that Cargo Library unit's compiled output.
type NativeAssetsExtractor struct{}

func (NativeAssetsExtractor) Name() string       { return "pub-native-assets" }
func (NativeAssetsExtractor) Stage() ports.Stage { return ports.Surface }

func (NativeAssetsExtractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	var out []domain.UnitFact
	for _, file := range v.Files() {
		if path.Base(file) != "build.dart" || path.Base(path.Dir(file)) != "hook" || ports.Vendored(file) {
			continue
		}
		pkgDir := path.Dir(path.Dir(file))
		if pkgDir == "." {
			pkgDir = ""
		}
		manifestFile := path.Join(pkgDir, "pubspec.yaml")
		raw, ok := v.Read(manifestFile)
		if !ok {
			continue
		}
		var p pubspec
		if err := yaml.Unmarshal(raw, &p); err != nil {
			return nil, fmt.Errorf("%s: %w", manifestFile, err)
		}
		_, direct := p.Dependencies["native_toolchain_rust"]
		_, dev := p.DevDependencies["native_toolchain_rust"]
		if !direct && !dev {
			continue
		}
		app, ok := ports.UnitOf(prior, v.Name(), file)
		if !ok || app.Path != pkgDir {
			continue
		}
		raw, _ = v.Read(file)
		src := ports.Source(v, "pub-native-assets", file)
		seen := map[domain.UnitKey]bool{}
		var bundles []domain.Bundle
		for _, ref := range dartStrings(string(raw)) {
			if !strings.HasSuffix(ref, "Cargo.toml") || strings.HasPrefix(ref, "/") {
				continue
			}
			target := path.Clean(path.Join(pkgDir, ref))
			if target == ".." || strings.HasPrefix(target, "../") {
				continue
			}
			if _, ok := v.Read(target); !ok {
				continue
			}
			lib, ok := ports.UnitOf(prior, v.Name(), target)
			if !ok || lib.UnitKey == app.UnitKey || lib.Kind != domain.Library || seen[lib.UnitKey] || !hasCargoFact(prior, lib.UnitKey) {
				continue
			}
			seen[lib.UnitKey] = true
			bundles = append(bundles, domain.Bundle{To: lib.UnitKey, Source: src})
		}
		if len(bundles) > 0 {
			out = append(out, domain.UnitFact{UnitKey: app.UnitKey, Path: app.Path, DisplayName: app.DisplayName, Kind: app.Kind, Provenance: domain.Extracted, Source: src, Bundles: bundles})
		}
	}
	return out, nil
}

// dartStrings returns single- and double-quoted Dart string literals, skipping line and block comments.
func dartStrings(src string) []string {
	var out []string
	for i := 0; i < len(src); {
		if i+1 < len(src) && src[i] == '/' && src[i+1] == '/' {
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < len(src) && src[i] == '/' && src[i+1] == '*' {
			i += 2
			for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			i += 2
			continue
		}
		raw := false
		if src[i] == 'r' && i+1 < len(src) && (src[i+1] == '\'' || src[i+1] == '"') {
			raw = true
			i++
		}
		if src[i] != '\'' && src[i] != '"' {
			i++
			continue
		}
		quote := src[i]
		start := i + 1
		i = start
		for i < len(src) {
			if !raw && src[i] == '\\' {
				i += 2
				continue
			}
			if src[i] == quote {
				break
			}
			i++
		}
		if i < len(src) {
			out = append(out, src[start:i])
		}
		i++
	}
	return out
}

// hasCargoFact reports whether a Unit has a Cargo fact; UnitOf can otherwise return a same-path Descriptor fact.
func hasCargoFact(prior []domain.UnitFact, key domain.UnitKey) bool {
	for _, u := range prior {
		if u.UnitKey == key && u.Source.Extractor == "cargo" {
			return true
		}
	}
	return false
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
