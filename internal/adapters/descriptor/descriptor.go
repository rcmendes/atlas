// Package descriptor reads a Repository's Descriptor (.atlas.yaml, else Backstage catalog-info.yaml) into facts.
package descriptor

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

const (
	atlasFile     = ".atlas.yaml"
	backstageFile = "catalog-info.yaml"
)

// Descriptor is what a Repository's people state: its Unit facts and whether it is a Knowledge repository.
type Descriptor = ports.Descriptor

type yamlComponent struct {
	Path    string   `yaml:"path"`
	Name    string   `yaml:"name"`
	Domains []string `yaml:"domains"`
	Remove  bool     `yaml:"remove"`
}

// yamlDeployment is a shallow Deployment a person states: the tool plus the names of shared Topics
// and data stores (names only, ADR-0004).
type yamlDeployment struct {
	Tool       string   `yaml:"tool"`
	Topics     []string `yaml:"topics"`
	DataStores []string `yaml:"data_stores"`
}

type yamlUnit struct {
	Path        string           `yaml:"path"`
	Name        string           `yaml:"name"`
	Kind        string           `yaml:"kind"`
	Owner       string           `yaml:"owner"`
	Domains     []string         `yaml:"domains"`
	Remove      bool             `yaml:"remove"`
	Components  []yamlComponent  `yaml:"components"`
	Deployments []yamlDeployment `yaml:"deployments"`
	Profile     *yamlProfile     `yaml:"profile"`
	EntryPoints []yamlEntryPoint `yaml:"entry_points"`
	Uses        []string         `yaml:"uses"`
}

// yamlEntryPoint is a command Entry point that only code holds; Path is a Repository-relative file.
type yamlEntryPoint struct {
	Name string `yaml:"name"`
	Path string `yaml:"path"`
	Line int    `yaml:"line"`
}

// yamlProfile is a Unit profile stated by people; it is never overwritten by Enrichment.
type yamlProfile struct {
	Purpose      string            `yaml:"purpose"`
	Capabilities []string          `yaml:"capabilities"`
	Concepts     []string          `yaml:"concepts"`
	OwningTeam   string            `yaml:"owning_team"`
	Stack        []string          `yaml:"stack"`
	Components   map[string]string `yaml:"components"`
}

// Read parses the Repository's Descriptor; a Repository without one gives an empty Descriptor.
// Errors name the file and are user-readable.
func Read(v ports.RepositoryView) (Descriptor, error) {
	if raw, ok := v.Read(atlasFile); ok {
		d, err := readAtlas(v, raw)
		if err != nil {
			return Descriptor{}, fmt.Errorf("invalid %s in %s: %w", atlasFile, v.Name(), err)
		}
		return d, nil
	}
	if raw, ok := v.Read(backstageFile); ok {
		d, err := readBackstage(v, raw)
		if err != nil {
			return Descriptor{}, fmt.Errorf("invalid %s in %s: %w", backstageFile, v.Name(), err)
		}
		return d, nil
	}
	return Descriptor{}, nil
}

func readAtlas(v ports.RepositoryView, raw []byte) (Descriptor, error) {
	var doc struct {
		Knowledge bool       `yaml:"knowledge"`
		Units     []yamlUnit `yaml:"units"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return Descriptor{}, err
	}
	d := Descriptor{Knowledge: doc.Knowledge}
	for i, u := range doc.Units {
		f, err := unitFact(v, u)
		if err != nil {
			return Descriptor{}, fmt.Errorf("units[%d]: %w", i, err)
		}
		d.Facts = append(d.Facts, f)
	}
	return d, nil
}

func cleanPath(p string) (string, error) {
	c := path.Clean(p)
	if c == "." {
		c = ""
	}
	if strings.HasPrefix(c, "/") || c == ".." || strings.HasPrefix(c, "../") {
		return "", fmt.Errorf("path %q must stay inside the Repository", p)
	}
	return c, nil
}

func unitFact(v ports.RepositoryView, u yamlUnit) (domain.UnitFact, error) {
	p, err := cleanPath(u.Path)
	if err != nil {
		return domain.UnitFact{}, err
	}
	key, err := domain.UnitKeyOf(v.Name(), p)
	if err != nil {
		return domain.UnitFact{}, err
	}
	src := ports.Source(v, "descriptor", atlasFile)
	f := domain.UnitFact{UnitKey: key, Path: p, DisplayName: u.Name, Owner: u.Owner, Domains: u.Domains, Removed: u.Remove,
		Provenance: domain.Descriptor, Source: src}
	if u.Kind != "" {
		if f.Kind, err = domain.UnitKindFrom(u.Kind); err != nil {
			return domain.UnitFact{}, err
		}
	}
	if y := u.Profile; y != nil {
		p := domain.UnitProfile{Purpose: y.Purpose, Capabilities: y.Capabilities, Concepts: y.Concepts, OwningTeam: y.OwningTeam, Stack: y.Stack, Components: map[domain.ComponentKey]string{}}
		for k, v := range y.Components {
			p.Components[domain.ComponentKey(k)] = v
		}
		prof, err := domain.UnitProfileFrom(p)
		if err != nil {
			return domain.UnitFact{}, fmt.Errorf("profile: %w", err)
		}
		f.Profile = &prof
	}
	for i, c := range u.Components {
		cp, err := cleanPath(c.Path)
		if err == nil && cp == "" {
			err = errors.New("path is required")
		}
		var ck domain.ComponentKey
		if err == nil {
			ck, err = domain.ComponentKeyOf(key, cp)
		}
		if err != nil {
			return domain.UnitFact{}, fmt.Errorf("components[%d]: %w", i, err)
		}
		f.Components = append(f.Components, domain.Component{Key: ck, Path: cp, DisplayName: c.Name, Domains: c.Domains,
			Removed: c.Remove, Provenance: domain.Descriptor, Source: src})
	}
	for i, d := range u.Deployments {
		dep := domain.Deployment{Tool: d.Tool, Unit: key, Topics: nonEmpty(d.Topics), DataStores: nonEmpty(d.DataStores), Source: src}
		if dep.Tool == "" && len(dep.Topics) == 0 && len(dep.DataStores) == 0 {
			return domain.UnitFact{}, fmt.Errorf("deployments[%d]: tool, topics or data_stores is required", i)
		}
		f.Deployments = append(f.Deployments, dep)
	}
	for i, e := range u.EntryPoints {
		ep, err := cleanPath(e.Path)
		if err == nil && (e.Name == "" || ep == "" || e.Line < 0) {
			err = errors.New("name and path are required, and line cannot be negative")
		}
		if err != nil {
			return domain.UnitFact{}, fmt.Errorf("entry_points[%d]: %w", i, err)
		}
		s := ports.Source(v, "descriptor", ep)
		s.Line = e.Line
		f.EntryPoints = append(f.EntryPoints, domain.EntryPoint{Kind: domain.CommandEntry, Name: e.Name, Source: s})
	}
	for i, c := range u.Uses {
		cp, err := cleanPath(c)
		if err == nil && cp == "" {
			err = errors.New("path is required")
		}
		if err != nil {
			return domain.UnitFact{}, fmt.Errorf("uses[%d]: %w", i, err)
		}
		f.Uses = append(f.Uses, domain.InterfaceUse{Kind: domain.ContractUse, Name: cp, Provider: v.Name(), Source: src})
	}
	return f, nil
}

func nonEmpty(in []string) []string {
	out := in[:0]
	for _, s := range in {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// readBackstage maps each `kind: Component` entity to the Unit at the Repository root.
// shortcut: one Unit at the root per entity; Backstage has no per-path Units, so use .atlas.yaml for those.
func readBackstage(v ports.RepositoryView, raw []byte) (Descriptor, error) {
	var d Descriptor
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	for {
		var e struct {
			Kind     string `yaml:"kind"`
			Metadata struct {
				Name  string `yaml:"name"`
				Title string `yaml:"title"`
			} `yaml:"metadata"`
			Spec struct {
				Type  string `yaml:"type"`
				Owner string `yaml:"owner"`
			} `yaml:"spec"`
		}
		if err := dec.Decode(&e); errors.Is(err, io.EOF) {
			return d, nil
		} else if err != nil {
			return Descriptor{}, err
		}
		if e.Kind != "Component" {
			continue
		}
		u := yamlUnit{Name: e.Metadata.Title, Owner: owner(e.Spec.Owner), Kind: map[string]string{
			"service": "Service", "library": "Library", "tool": "Tool", "website": "App", "app": "App"}[e.Spec.Type]}
		if u.Name == "" {
			u.Name = e.Metadata.Name
		}
		f, err := unitFact(v, u)
		if err != nil {
			return Descriptor{}, err
		}
		f.Source.Location = backstageFile
		d.Facts = append(d.Facts, f)
	}
}

// owner turns a Backstage entity ref such as group:default/team-a into team-a.
func owner(ref string) string {
	ref = ref[strings.Index(ref, ":")+1:]
	return ref[strings.LastIndex(ref, "/")+1:]
}
