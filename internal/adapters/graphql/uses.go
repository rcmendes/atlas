package graphql

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// maxConfigDepth caps pom nesting so a hostile file cannot grow the element stack without bound.
const maxConfigDepth = 64

// schemaUses reads a GraphQL client codegen config and returns the schema names it states, in file order. Two
// public configs are known: the graphql-codegen Maven plugin's graphqlSchemaPaths in a pom.xml, and the
// graphql-codegen (Node) schema key in codegen.yml or codegen.yaml. Any other file returns nothing.
// shortcut: only those two formats; an in-house plugin's element is a Convention rule, not read here.
func schemaUses(file string, raw []byte) ([]string, error) {
	var names []string
	var err error
	switch path.Base(file) {
	case "pom.xml":
		if isBuildOutput(file) {
			return nil, nil
		}
		names, err = pomSchemas(raw)
	case "codegen.yml", "codegen.yaml":
		names, err = yamlSchemas(raw)
	default:
		return nil, nil
	}
	var out []string
	for _, n := range names {
		if n = schemaName(n); n != "" {
			out = append(out, n)
		}
	}
	return out, err
}

// isBuildOutput reports whether a pom sits under src or target, where it is test data or build output.
func isBuildOutput(file string) bool {
	for _, seg := range strings.Split(path.Dir(file), "/") {
		if seg == "src" || seg == "target" {
			return true
		}
	}
	return false
}

func pomSchemas(raw []byte) ([]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var stack []string
	var text strings.Builder
	var out []string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			text.Reset()
			if len(stack) > maxConfigDepth {
				return out, errors.New("nested too deep")
			}
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			if len(stack) >= 2 && stack[len(stack)-2] == "graphqlSchemaPaths" {
				out = append(out, strings.TrimSpace(text.String()))
			}
			text.Reset()
			stack = stack[:len(stack)-1]
		}
	}
}

func yamlSchemas(raw []byte) ([]string, error) {
	var doc struct {
		Schema yaml.Node `yaml:"schema"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	var out []string
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		switch n.Kind {
		case yaml.ScalarNode:
			out = append(out, n.Value)
		case yaml.SequenceNode:
			for _, c := range n.Content {
				walk(c)
			}
		case yaml.MappingNode: // `- <source>: {options}`: the key is the source, the options are never read
			for i := 0; i+1 < len(n.Content); i += 2 {
				out = append(out, n.Content[i].Value)
			}
		}
	}
	walk(&doc.Schema)
	return out, nil
}

// schemaName turns what a config states into the name a use records: a path without placeholders or leading
// relative parts. An endpoint (anything with a URL scheme) is dropped whole, so no host, credential or token is kept.
func schemaName(s string) string {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "://") {
		return ""
	}
	if strings.HasPrefix(s, "${") { // ${project.basedir}/...: the module folder, not part of the schema's own path
		if _, rest, ok := strings.Cut(s, "}"); ok {
			s = rest
		}
	}
	s = path.Clean(strings.ReplaceAll(s, "\\", "/"))
	for {
		switch {
		case strings.HasPrefix(s, "../"):
			s = s[3:]
		case strings.HasPrefix(s, "./"):
			s = s[2:]
		case strings.HasPrefix(s, "/"):
			s = s[1:]
		default:
			if s == "." || s == ".." {
				return ""
			}
			return s
		}
	}
}

// uses reads every codegen config of the view into one fact per Unit, Uses sorted by name.
func uses(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, ports.Warnings) {
	byUnit := map[domain.UnitKey]*domain.UnitFact{}
	var warns ports.Warnings
	for _, file := range v.Files() {
		if b := path.Base(file); b != "pom.xml" && b != "codegen.yml" && b != "codegen.yaml" {
			continue
		}
		unit, ok := ports.UnitOf(prior, v.Name(), file)
		if !ok {
			continue
		}
		raw, readable := v.Read(file)
		if !readable {
			warns = append(warns, file+": codegen config not read: file unreadable")
			continue
		}
		names, err := schemaUses(file, raw)
		if err != nil {
			warns = append(warns, file+": codegen config not read: "+err.Error())
		}
		for _, n := range names {
			src := ports.Source(v, "graphql", file)
			f := byUnit[unit.UnitKey]
			if f == nil {
				f = &domain.UnitFact{UnitKey: unit.UnitKey, Path: unit.Path, DisplayName: unit.DisplayName, Kind: unit.Kind,
					Provenance: domain.Extracted, Source: src}
				byUnit[unit.UnitKey] = f
			}
			dup := false
			for _, u := range f.Uses {
				dup = dup || u.Name == n && u.Kind == domain.GraphQLSchemaUse
			}
			if !dup {
				f.Uses = append(f.Uses, domain.InterfaceUse{Kind: domain.GraphQLSchemaUse, Name: n, Source: src})
			}
		}
	}
	keys := make([]domain.UnitKey, 0, len(byUnit))
	for k := range byUnit {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	out := make([]domain.UnitFact, 0, len(keys))
	for _, k := range keys {
		sort.Slice(byUnit[k].Uses, func(i, j int) bool { return byUnit[k].Uses[i].Name < byUnit[k].Uses[j].Name })
		out = append(out, *byUnit[k])
	}
	return out, warns
}
