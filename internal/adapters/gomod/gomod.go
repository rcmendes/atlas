package gomod

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

// Extractor reads go.mod files: each module is a Unit named by its module path, so other Units'
// requires and replaces resolve to it by name. A `package main` makes it a Tool, or a Service when it imports net/http.
// shortcut: main detection is a regexp over .go sources and the Service signal is net/http only; add Dockerfile/OpenAPI signals via those Extractors.
type Extractor struct{}

func (Extractor) Name() string       { return "gomod" }
func (Extractor) Stage() ports.Stage { return ports.Structure }

var (
	mainRe = regexp.MustCompile(`(?m)^package\s+main\b`)
	httpRe = regexp.MustCompile(`"net/http"`)
	// a module path whose first element looks like a host is fetched from git by tag.
	hostRe = regexp.MustCompile(`^[^/\s]+\.[^/\s]+/[^/\s]+/[^/\s]+`)
)

func (Extractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	var dirs []string
	mods := map[string]*modfile.File{}
	for _, file := range v.Files() {
		if path.Base(file) != "go.mod" || ports.Vendored(file) {
			continue
		}
		raw, _ := v.Read(file)
		f, err := modfile.Parse(file, raw, func(_, v string) (string, error) { return v, nil })
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if f.Module == nil {
			continue
		}
		dir := strings.TrimSuffix(path.Dir(file), ".")
		dirs = append(dirs, dir)
		mods[dir] = f
	}
	var facts []domain.UnitFact
	for _, dir := range dirs {
		f := mods[dir]
		key, err := domain.UnitKeyOf(v.Name(), dir)
		if err != nil {
			return nil, err
		}
		file := path.Join(dir, "go.mod")
		s := domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "gomod", Location: file}
		u := domain.UnitFact{UnitKey: key, Path: dir, DisplayName: f.Module.Mod.Path, Kind: kind(v, dir, dirs), Provenance: domain.Extracted, Source: s}
		for _, r := range f.Require {
			u.Dependencies = append(u.Dependencies, dependency(r.Mod, f.Replace, s))
		}
		facts = append(facts, u)
	}
	return facts, nil
}

// kind is Tool or Service when a package main lives in the module (not in a nested module), else Library.
func kind(v ports.RepositoryView, dir string, all []string) domain.UnitKind {
	k, isMain := domain.Library, false
	for _, file := range v.Files() {
		if !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") || !within(file, dir) {
			continue
		}
		owner := ""
		for _, d := range all {
			if within(file, d) && len(d) > len(owner) {
				owner = d
			}
		}
		if owner != dir {
			continue
		}
		raw, _ := v.Read(file)
		if mainRe.Match(raw) {
			isMain = true
			if httpRe.Match(raw) {
				return domain.Service
			}
		}
	}
	if isMain {
		k = domain.Tool
	}
	return k
}

// dependency applies the first matching replace: a local path stays Internal and keeps the required version as Pin;
// a module replacement swaps the name and version.
func dependency(m module.Version, replaces []*modfile.Replace, s domain.Source) domain.Dependency {
	d := domain.Dependency{Name: m.Path, Pin: m.Version, Source: s}
	for _, r := range replaces {
		if r.Old.Path != m.Path || (r.Old.Version != "" && r.Old.Version != m.Version) {
			continue
		}
		if r.New.Version == "" {
			d.Kind = domain.PathDependency
			return d
		}
		d.Name, d.Pin = r.New.Path, r.New.Version
		break
	}
	d.Kind = domain.RegistryDependency
	if hostRe.MatchString(d.Name) {
		d.Kind, d.GitURL = domain.GitDependency, "https://"+d.Name
	}
	return d
}

// within reports whether file lives under dir ("" is the Repository root).
func within(file, dir string) bool { return dir == "" || strings.HasPrefix(file, dir+"/") }
