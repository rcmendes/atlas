package grpc

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"unicode"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// Extractor reads .proto files: each file with services is a gRPC Interface provided by its Unit,
// and each rpc method is an Entry point. Only identifiers are read, never comments (ADR 0011).
type Extractor struct{}

func (Extractor) Name() string       { return "grpc" }
func (Extractor) Stage() ports.Stage { return ports.Surface }

type method struct {
	name string
	line int
}

func (Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	var out []domain.UnitFact
	var warns ports.Warnings
	for _, file := range v.Files() {
		if !strings.HasSuffix(file, ".proto") {
			continue
		}
		unit, ok := ports.UnitOf(prior, v.Name(), file)
		if !ok || ports.Vendored(file) || ports.UsedContract(prior, unit.UnitKey, file) {
			continue
		}
		raw, _ := v.Read(file)
		methods, err := parse(string(raw))
		if err != nil {
			warns = append(warns, fmt.Sprintf("%s: skipped, malformed contract: %v", file, err))
			continue
		}
		if len(methods) == 0 {
			continue // messages only, or services with no rpc: no Interface
		}
		src := ports.Source(v, "grpc", file)
		name := path.Base(file)
		f := domain.UnitFact{
			UnitKey: unit.UnitKey, Path: unit.Path, DisplayName: unit.DisplayName, Kind: unit.Kind,
			Provenance: domain.Extracted, Source: src,
			Provides: []domain.Interface{{Kind: domain.GRPC, Name: name, Provenance: domain.Extracted, Source: src}},
		}
		comp := ports.ComponentOf(prior, unit.UnitKey, unit.Path, file)
		ref := &domain.InterfaceRef{Kind: domain.GRPC, Name: name}
		for _, m := range methods {
			s := src
			s.Line = m.line
			f.EntryPoints = append(f.EntryPoints, domain.EntryPoint{Component: comp, Kind: domain.OperationEntry, Name: m.name, Source: s, Interface: ref})
		}
		out = append(out, f)
	}
	if len(warns) > 0 {
		return out, warns
	}
	return out, nil
}

type token struct {
	text string
	line int
}

// lex drops comments and string literals, and yields identifiers and single punctuation characters.
func lex(s string) ([]token, error) {
	var toks []token
	line := 1
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return nil, errors.New("unterminated comment")
			}
			line += strings.Count(s[i:i+2+end], "\n")
			i += end + 4
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(s) && s[j] != c && s[j] != '\n' {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(s) || s[j] != c {
				return nil, fmt.Errorf("line %d: unterminated string", line)
			}
			i = j + 1
		case c == '_' || unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c)):
			j := i
			for j < len(s) && (s[j] == '_' || s[j] == '.' || unicode.IsLetter(rune(s[j])) || unicode.IsDigit(rune(s[j]))) {
				j++
			}
			toks = append(toks, token{s[i:j], line})
			i = j
		case c == ' ' || c == '\t' || c == '\r':
			i++
		default:
			toks = append(toks, token{string(c), line})
			i++
		}
	}
	return toks, nil
}

// parse lists "<package>.<Service>/<Method>" for every rpc, in file order.
func parse(src string) ([]method, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	var out []method
	var pkg, svc string
	depth, svcDepth := 0, -1
	for i, t := range toks {
		next := func(n int) string {
			if i+n < len(toks) {
				return toks[i+n].text
			}
			return ""
		}
		switch t.text {
		case "{":
			depth++
		case "}":
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("line %d: unbalanced braces", t.line)
			}
			if depth == svcDepth {
				svc, svcDepth = "", -1
			}
		case "package":
			if depth == 0 && next(2) == ";" {
				pkg = next(1)
			}
		case "service":
			if depth == 0 && next(2) == "{" {
				svc, svcDepth = next(1), 0
			}
		case "rpc":
			if svc != "" && depth == svcDepth+1 && next(2) == "(" {
				full := svc
				if pkg != "" {
					full = pkg + "." + svc
				}
				out = append(out, method{full + "/" + next(1), t.line})
			}
		}
	}
	if depth != 0 {
		return nil, errors.New("unbalanced braces")
	}
	return out, nil
}
