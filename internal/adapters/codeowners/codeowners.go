// Package codeowners reads CODEOWNERS as the fallback source of a Unit's owner.
package codeowners

import (
	"path"
	"strings"

	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

// Extractor gives each Unit of the Repository the first owner of the last CODEOWNERS rule covering its path.
// shortcut: supports `*`, directory prefixes and exact paths only (no globs); upgrade when a real file needs more.
type Extractor struct{}

func (Extractor) Name() string       { return "codeowners" }
func (Extractor) Stage() ports.Stage { return ports.Surface }

type rule struct{ pattern, owner string }

func (r rule) covers(p string) bool {
	pat := strings.Trim(r.pattern, "/")
	return r.pattern == "*" || pat == p || strings.HasPrefix(p, pat+"/")
}

func (Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	var raw []byte
	for _, f := range []string{"CODEOWNERS", ".github/CODEOWNERS", "docs/CODEOWNERS"} {
		if b, ok := v.Read(f); ok {
			raw = b
			break
		}
	}
	var rules []rule
	for _, line := range strings.Split(string(raw), "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		if f := strings.Fields(line); len(f) >= 2 {
			rules = append(rules, rule{f[0], strings.TrimPrefix(f[1], "@")})
		}
	}
	var out []domain.UnitFact
	seen := map[domain.UnitKey]bool{}
	for _, u := range prior {
		if u.Source.Repository != v.Name() || seen[u.UnitKey] {
			continue
		}
		seen[u.UnitKey] = true
		p := path.Clean("/" + u.Path)[1:]
		for i := len(rules) - 1; i >= 0; i-- {
			if rules[i].covers(p) {
				out = append(out, domain.UnitFact{UnitKey: u.UnitKey, Path: u.Path, Owner: rules[i].owner, Provenance: domain.Extracted,
					Source: domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "codeowners", Location: "CODEOWNERS"}})
				break
			}
		}
	}
	return out, nil
}
