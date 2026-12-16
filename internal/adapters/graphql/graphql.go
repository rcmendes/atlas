package graphql

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// Extractor reads GraphQL schema files: each one that defines root fields is a GraphQL Interface provided by the
// Unit that holds it, with one Entry point per Query, Mutation and Subscription field.
// shortcut: root types are found by their default names; a `schema { query: Root }` rename is not followed.
type Extractor struct{}

func (Extractor) Name() string       { return "graphql" }
func (Extractor) Stage() ports.Stage { return ports.Surface }

var roots = map[string]bool{"Query": true, "Mutation": true, "Subscription": true}

func (Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	var out []domain.UnitFact
	var warns ports.Warnings
	for _, file := range v.Files() {
		switch strings.ToLower(path.Ext(file)) {
		case ".graphql", ".graphqls", ".gql":
		default:
			continue
		}
		unit, ok := ports.UnitOf(prior, v.Name(), file)
		if !ok || ports.UsedContract(prior, unit.UnitKey, file) {
			continue
		}
		raw, _ := v.Read(file)
		fields, err := rootFields(string(raw))
		if err != nil {
			warns = append(warns, fmt.Sprintf("%s: skipped, malformed contract: %v", file, err))
			continue
		}
		if len(fields) == 0 {
			continue
		}
		src := ports.Source(v, "graphql", file)
		f := domain.UnitFact{
			UnitKey: unit.UnitKey, Path: unit.Path, DisplayName: unit.DisplayName, Kind: unit.Kind,
			Provenance: domain.Extracted, Source: src,
			Provides: []domain.Interface{{Kind: domain.GraphQL, Name: file, Provenance: domain.Extracted, Source: src}},
		}
		comp := ports.ComponentOf(prior, unit.UnitKey, unit.Path, file)
		ref := &domain.InterfaceRef{Kind: domain.GraphQL, Name: file}
		for _, fl := range fields {
			s := src
			s.Line = fl.line
			f.EntryPoints = append(f.EntryPoints, domain.EntryPoint{Component: comp, Kind: domain.OperationEntry, Name: fl.name, Source: s, Interface: ref})
		}
		out = append(out, f)
	}
	useFacts, useWarns := uses(v, prior)
	out = append(out, useFacts...)
	warns = append(warns, useWarns...)
	if len(warns) > 0 {
		return out, warns
	}
	return out, nil
}

type field struct {
	name string
	line int
}

type token struct {
	text string // a name, or one punctuation character
	line int
	name bool
}

// lex drops whitespace, commas, comments and strings, so descriptions never reach the parser.
func lex(s string) ([]token, error) {
	var toks []token
	line := 1
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r' || c == ',':
			i++
		case c == '#':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '"':
			end := 1
			if strings.HasPrefix(s[i:], `"""`) {
				end = 3
				j := i + 3
				for j < len(s) && !(strings.HasPrefix(s[j:], `"""`) && s[j-1] != '\\') {
					j++
				}
				if j >= len(s) {
					return nil, errors.New("unterminated block string")
				}
				line += strings.Count(s[i:j], "\n")
				i = j + 3
				continue
			}
			j := i + end
			for j < len(s) && s[j] != '"' && s[j] != '\n' {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(s) || s[j] != '"' {
				return nil, fmt.Errorf("line %d: unterminated string", line)
			}
			i = j + 1
		case c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			j := i
			for j < len(s) && (s[j] == '_' || s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z' || s[j] >= '0' && s[j] <= '9') {
				j++
			}
			toks = append(toks, token{s[i:j], line, true})
			i = j
		default:
			toks = append(toks, token{string(c), line, false})
			i++
		}
	}
	return toks, nil
}

type parser struct {
	t []token
	i int
}

func (p *parser) at(text string) bool { return p.i < len(p.t) && p.t[p.i].text == text }

// skipGroup steps over a balanced (...), [...] or {...} group; p.i is on its opener.
func (p *parser) skipGroup() error {
	depth := 0
	for ; p.i < len(p.t); p.i++ {
		switch p.t[p.i].text {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
			if depth == 0 {
				p.i++
				return nil
			}
		}
	}
	return errors.New("unbalanced brackets")
}

func rootFields(src string) ([]field, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{t: toks}
	var out []field
	for p.i < len(p.t) {
		tk := p.t[p.i]
		if tk.text == "extend" && p.i+1 < len(p.t) {
			p.i++
			tk = p.t[p.i]
		}
		if tk.text == "type" && p.i+1 < len(p.t) && roots[p.t[p.i+1].text] {
			root := p.t[p.i+1].text
			p.i += 2
			for p.i < len(p.t) && !p.at("{") && !p.at("type") && !p.at("extend") {
				if p.at("(") {
					if err := p.skipGroup(); err != nil {
						return nil, err
					}
				} else {
					p.i++
				}
			}
			if !p.at("{") {
				continue // `type Query` with no body
			}
			fs, err := p.fields(root)
			if err != nil {
				return nil, err
			}
			out = append(out, fs...)
			continue
		}
		switch tk.text {
		case "(", "[", "{":
			if err := p.skipGroup(); err != nil {
				return nil, err
			}
		case ")", "]", "}":
			return nil, fmt.Errorf("line %d: unexpected %q", tk.line, tk.text)
		default:
			p.i++
		}
	}
	return out, nil
}

// fields reads `{ name(args): Type @dir ... }`; p.i is on the opening brace.
func (p *parser) fields(root string) ([]field, error) {
	p.i++
	var out []field
	for p.i < len(p.t) && !p.at("}") {
		if !p.t[p.i].name {
			return nil, fmt.Errorf("line %d: unexpected %q in %s", p.t[p.i].line, p.t[p.i].text, root)
		}
		out = append(out, field{root + "." + p.t[p.i].text, p.t[p.i].line})
		p.i++
		if p.at("(") {
			if err := p.skipGroup(); err != nil {
				return nil, err
			}
		}
		if !p.at(":") {
			return nil, fmt.Errorf("line %d: field %s has no type", p.t[min(p.i, len(p.t)-1)].line, out[len(out)-1].name)
		}
		p.i++
		for p.at("[") {
			p.i++
		}
		if p.i >= len(p.t) || !p.t[p.i].name {
			return nil, errors.New("missing field type")
		}
		p.i++
		for p.at("]") || p.at("!") {
			p.i++
		}
		for p.at("@") {
			p.i += 2
			if p.at("(") {
				if err := p.skipGroup(); err != nil {
					return nil, err
				}
			}
		}
	}
	if !p.at("}") {
		return nil, fmt.Errorf("%s: missing closing brace", root)
	}
	p.i++
	return out, nil
}
