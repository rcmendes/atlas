package openapi

import (
	"fmt"
	"net/url"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// Extractor reads OpenAPI/Swagger documents: each one is an HTTP Interface provided by the Unit that holds it.
type Extractor struct{}

func (Extractor) Name() string       { return "openapi" }
func (Extractor) Stage() ports.Stage { return ports.Surface }

type doc struct {
	OpenAPI string `yaml:"openapi"`
	Swagger string `yaml:"swagger"`
	Host    string `yaml:"host"`
	Info    struct {
		Title string `yaml:"title"`
	} `yaml:"info"`
	Servers []struct {
		URL string `yaml:"url"`
	} `yaml:"servers"`
}

func (Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	var out []domain.UnitFact
	var warns ports.Warnings
	for _, file := range v.Files() {
		if !ports.IsOpenAPIDoc(file) {
			continue
		}
		unit, ok := ports.UnitOf(prior, v.Name(), file)
		if !ok || ports.Vendored(file) || ports.UsedContract(prior, unit.UnitKey, file) {
			continue // outside any Unit
		}
		raw, _ := v.Read(file)
		var root yaml.Node
		var d doc
		err := yaml.Unmarshal(raw, &root)
		if err == nil && root.Kind != 0 {
			err = root.Decode(&d)
		}
		if err != nil {
			warns = append(warns, fmt.Sprintf("%s: skipped, malformed contract: %v", file, err))
			continue
		}
		if d.OpenAPI == "" && d.Swagger == "" {
			continue // not an OpenAPI document
		}
		src := ports.Source(v, "openapi", file)
		name := strings.TrimSpace(d.Info.Title)
		if name == "" {
			name = unit.DisplayName
		}
		raws := []string{d.Host}
		for _, s := range d.Servers {
			raws = append(raws, s.URL)
		}
		var hosts []domain.Host
		for _, r := range raws {
			if h, err := hostOf(r); err == nil {
				hosts = append(hosts, h)
			}
		}
		f := domain.UnitFact{
			UnitKey: unit.UnitKey, Path: unit.Path, DisplayName: unit.DisplayName, Kind: unit.Kind,
			Provenance: domain.Extracted, Source: src,
			Provides: []domain.Interface{{Kind: domain.HTTP, Name: name, BaseHosts: hosts, Provenance: domain.Extracted, Source: src}},
		}
		comp := ports.ComponentOf(prior, unit.UnitKey, unit.Path, file)
		ref := &domain.InterfaceRef{Kind: domain.HTTP, Name: name}
		for _, o := range operations(&root) {
			s := src
			s.Line = o.line
			f.EntryPoints = append(f.EntryPoints, domain.EntryPoint{Component: comp, Kind: domain.OperationEntry, Name: o.name, Source: s, Interface: ref})
		}
		out = append(out, f)
	}
	if len(warns) > 0 {
		return out, warns
	}
	return out, nil
}

type operation struct {
	name string
	line int
}

var methods = map[string]bool{"get": true, "put": true, "post": true, "delete": true, "options": true, "head": true, "patch": true, "trace": true}

// operations lists method plus path for each entry under `paths`, in file order. Only keys are read, never descriptions.
func operations(root *yaml.Node) []operation {
	n := root
	if n.Kind == yaml.DocumentNode && len(n.Content) > 0 {
		n = n.Content[0]
	}
	var out []operation
	for i := 0; n.Kind == yaml.MappingNode && i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value != "paths" || n.Content[i+1].Kind != yaml.MappingNode {
			continue
		}
		paths := n.Content[i+1].Content
		for j := 0; j+1 < len(paths); j += 2 {
			item := paths[j+1]
			for k := 0; item.Kind == yaml.MappingNode && k+1 < len(item.Content); k += 2 {
				if m := item.Content[k]; methods[strings.ToLower(m.Value)] {
					out = append(out, operation{strings.ToUpper(m.Value) + " " + paths[j].Value, m.Line})
				}
			}
		}
	}
	return out
}

// hostOf takes a server URL or bare host; relative and templated servers have no usable host.
func hostOf(s string) (domain.Host, error) {
	if !strings.Contains(s, "://") {
		s = "//" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", err
	}
	return domain.HostFrom(u.Hostname())
}
