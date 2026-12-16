package conventions

import (
	"fmt"
	"path"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// Extractor applies the Workspace's Convention rules: a matching file becomes a used Interface with a Pin.
// Keys are top-level or dotted paths into nested objects of JSON/YAML files.
type Extractor struct{ Rules []domain.ConventionRule }

func (Extractor) Name() string       { return "conventions" }
func (Extractor) Stage() ports.Stage { return ports.Surface }

func (x Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	var out []domain.UnitFact
	for _, rule := range x.Rules {
		if rule.Kind != domain.PinnedContractKind {
			return nil, fmt.Errorf("convention rule %q: unknown kind %q", rule.Name, rule.Kind)
		}
		for _, file := range v.Files() {
			if ok, _ := path.Match(rule.File, path.Base(file)); !ok {
				continue
			}
			unit, ok := ports.UnitOf(prior, v.Name(), file)
			raw, _ := v.Read(file)
			var doc map[string]any // YAML parses JSON too
			if !ok || yaml.Unmarshal(raw, &doc) != nil {
				continue
			}
			provider, err := domain.RepositoryNameFrom(str(lookup(doc, rule.Provider)))
			tag, asset := str(lookup(doc, rule.Tag)), str(lookup(doc, rule.Asset))
			if err != nil || tag == "" || asset == "" {
				continue
			}
			src := ports.Source(v, "conventions", file)
			out = append(out, domain.UnitFact{
				UnitKey: unit.UnitKey, Path: unit.Path, DisplayName: unit.DisplayName, Kind: unit.Kind,
				Provenance: domain.Extracted, Source: src,
				Uses: []domain.InterfaceUse{{Kind: domain.ContractUse, Name: asset, Provider: provider, Pin: tag, Source: src}},
			})
		}
	}
	return out, nil
}

func str(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// lookup finds key in doc: a literal top-level key first, else a dotted path through nested objects.
func lookup(doc map[string]any, key string) any {
	if v, ok := doc[key]; ok {
		return v
	}
	var cur any = doc
	for _, seg := range strings.Split(key, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		if cur, ok = m[seg]; !ok {
			return nil
		}
	}
	return cur
}
