package docker

import (
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

// Extractor reads Dockerfiles: one beside a Unit makes it a Service and records a shallow Deployment (tool and Unit only).
type Extractor struct{}

func (Extractor) Name() string       { return "dockerfile" }
func (Extractor) Stage() ports.Stage { return ports.Deployment }

func (Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	var out []domain.UnitFact
	seen := map[domain.UnitKey]bool{}
	for _, file := range v.Files() {
		if !ports.IsDockerfile(file) {
			continue
		}
		unit, ok := ports.UnitOf(prior, v.Name(), file)
		if !ok || seen[unit.UnitKey] {
			continue
		}
		seen[unit.UnitKey] = true
		src := ports.Source(v, "dockerfile", file)
		out = append(out, domain.UnitFact{
			UnitKey: unit.UnitKey, Path: unit.Path, DisplayName: unit.DisplayName, Kind: domain.Service,
			Provenance: domain.Extracted, Source: src,
			Deployments: []domain.Deployment{{Tool: "Docker", Unit: unit.UnitKey, Source: src}},
		})
	}
	return out, nil
}
