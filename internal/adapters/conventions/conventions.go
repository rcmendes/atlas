package conventions

import (
	"path"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

// Extractor applies the Workspace's Convention rules: a matching file becomes a used Interface with a Pin.
// shortcut: top-level keys of JSON/YAML files only; add dotted paths when a house convention nests them.
type Extractor struct{ Rules []domain.ConventionRule }

func (Extractor) Name() string       { return "conventions" }
func (Extractor) Stage() ports.Stage { return ports.Surface }

func (x Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	var out []domain.UnitFact
	for _, rule := range x.Rules {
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
			provider, err := domain.RepositoryNameFrom(str(doc[rule.Provider]))
			tag, asset := str(doc[rule.Tag]), str(doc[rule.Asset])
			if err != nil || tag == "" || asset == "" {
				continue
			}
			src := domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "conventions", Location: file}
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
