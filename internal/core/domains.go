package core

import (
	"sort"
	"strings"
	"unicode"

	"github.com/rcmendes/atlas/internal/domain"
)

type componentDomainAggregate struct {
	key         domain.ComponentKey
	path        string
	displayName string
	displayRank int
	removed     bool
	stated      bool
}

type unitDomainAggregate struct {
	key         domain.UnitKey
	repository  domain.RepositoryName
	path        string
	displayName string
	displayRank int
	removed     bool
	stated      bool
	components  map[domain.ComponentKey]*componentDomainAggregate
}

func provenanceRank(p domain.Provenance) int {
	if r, ok := rank[p]; ok {
		return r
	}
	return rank[domain.Inferred]
}

// InferDomainFacts infers Domain attachments from the names of product areas documented by Knowledge repositories.
// A product-area token shared with a Component path or display name attaches the Domain to that Component; a Unit
// without Components is matched as a whole instead. The result is Inferred and yields to any Domain already stated
// by a Descriptor or Extractor at the same level.
func InferDomainFacts(facts []domain.UnitFact, areas []domain.ProductArea) []domain.UnitFact {
	areas = canonicalProductAreas(areas)
	if len(areas) == 0 {
		return nil
	}
	units := aggregateDomainFacts(facts)
	keys := make([]string, 0, len(units))
	for key := range units {
		keys = append(keys, string(key))
	}
	sort.Strings(keys)
	var out []domain.UnitFact
	for _, key := range keys {
		u := units[domain.UnitKey(key)]
		if u.removed {
			continue
		}
		comps := activeComponents(u)
		for _, area := range areas {
			fact := domain.UnitFact{UnitKey: u.key, Path: u.path, Provenance: domain.Inferred, Source: area.Source}
			if len(comps) > 0 {
				for _, comp := range comps {
					if comp.removed || comp.stated || !sharesToken(comp.path+" "+comp.displayName, area.Name) {
						continue
					}
					fact.Components = append(fact.Components, domain.Component{
						Key: comp.key, Path: comp.path, DisplayName: comp.displayName, Domains: []string{area.Name},
						Provenance: domain.Inferred, Source: area.Source,
					})
				}
			} else if !u.stated && sharesToken(unitDomainCandidate(u), area.Name) {
				fact.Domains = []string{area.Name}
			}
			if len(fact.Domains) > 0 || len(fact.Components) > 0 {
				out = append(out, fact)
			}
		}
	}
	return out
}

func canonicalProductAreas(areas []domain.ProductArea) []domain.ProductArea {
	sorted := append([]domain.ProductArea(nil), areas...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Name != sorted[j].Name {
			return sorted[i].Name < sorted[j].Name
		}
		if sorted[i].Source.Repository != sorted[j].Source.Repository {
			return sorted[i].Source.Repository < sorted[j].Source.Repository
		}
		return sorted[i].Source.Location < sorted[j].Source.Location
	})
	out := make([]domain.ProductArea, 0, len(sorted))
	seen := map[string]bool{}
	for _, area := range sorted {
		if area.Name == "" || seen[area.Name] {
			continue
		}
		seen[area.Name] = true
		out = append(out, area)
	}
	return out
}

func aggregateDomainFacts(facts []domain.UnitFact) map[domain.UnitKey]*unitDomainAggregate {
	units := map[domain.UnitKey]*unitDomainAggregate{}
	for _, fact := range facts {
		u := units[fact.UnitKey]
		if u == nil {
			u = &unitDomainAggregate{key: fact.UnitKey, repository: fact.Source.Repository, path: fact.Path, displayRank: len(rank) + 1, components: map[domain.ComponentKey]*componentDomainAggregate{}}
			units[fact.UnitKey] = u
		}
		if u.repository == "" {
			u.repository = fact.Source.Repository
		}
		u.removed = u.removed || fact.Removed
		if len(fact.Domains) > 0 && provenanceRank(fact.Provenance) <= rank[domain.Extracted] {
			u.stated = true
		}
		if fact.DisplayName != "" && provenanceRank(fact.Provenance) < u.displayRank {
			u.displayName = fact.DisplayName
			u.displayRank = provenanceRank(fact.Provenance)
		}
		for _, source := range fact.Components {
			c := u.components[source.Key]
			if c == nil {
				c = &componentDomainAggregate{key: source.Key, path: source.Path, displayRank: len(rank) + 1}
				u.components[source.Key] = c
			}
			c.removed = c.removed || source.Removed
			if len(source.Domains) > 0 && provenanceRank(source.Provenance) <= rank[domain.Extracted] {
				c.stated = true
			}
			if source.DisplayName != "" && provenanceRank(source.Provenance) < c.displayRank {
				c.displayName = source.DisplayName
				c.displayRank = provenanceRank(source.Provenance)
			}
		}
	}
	return units
}

func activeComponents(u *unitDomainAggregate) []*componentDomainAggregate {
	keys := make([]string, 0, len(u.components))
	for key, comp := range u.components {
		if !comp.removed {
			keys = append(keys, string(key))
		}
	}
	sort.Strings(keys)
	out := make([]*componentDomainAggregate, 0, len(keys))
	for _, key := range keys {
		out = append(out, u.components[domain.ComponentKey(key)])
	}
	return out
}

func unitDomainCandidate(u *unitDomainAggregate) string {
	parts := u.path + " " + u.displayName
	if u.path == "" {
		parts += " " + u.repository.Folder()
	}
	return parts
}

func sharesToken(candidate, area string) bool {
	candidates := tokenSet(candidate)
	for token := range tokenSet(area) {
		if candidates[token] {
			return true
		}
	}
	return false
}

func tokenSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, token := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if len(token) > 1 {
			out[token] = true
		}
	}
	return out
}
