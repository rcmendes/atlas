package core

import (
	"hash/fnv"
	"sort"

	"github.com/apoema/atlas/internal/domain"
)

// BenchmarkCase is a past Requirement with the Repositories and Components its changes touched as ground truth.
type BenchmarkCase struct {
	ID           domain.RequirementID    `json:"id"`
	Repositories []domain.RepositoryName `json:"repositories"`
	Components   []domain.ComponentKey   `json:"components"`
}

// DiscoveryAnswer is what an agent's Discovery named for one case.
type DiscoveryAnswer struct {
	Repositories []domain.RepositoryName `json:"repositories"`
	Components   []domain.ComponentKey   `json:"components"`
}

// Score counts items found, missed and wrongly added against the ground truth.
type Score struct {
	Found   []string `json:"found"`
	Missed  []string `json:"missed"`
	Added   []string `json:"wronglyAdded"`
	Recall  float64  `json:"recall"`
	Precise float64  `json:"precision"`
}

// CaseScore is the score of one case, split by what was named.
type CaseScore struct {
	ID           domain.RequirementID `json:"id"`
	Repositories Score                `json:"repositories"`
	Components   Score                `json:"components"`
}

// BuildBenchmarkCases derives one case per Requirement cited in the Map's history, sorted by ID.
func BuildBenchmarkCases(units []MapUnit) []BenchmarkCase {
	repos := map[domain.RequirementID]map[domain.RepositoryName]bool{}
	comps := map[domain.RequirementID]map[domain.ComponentKey]bool{}
	for _, u := range units {
		for _, e := range u.Requirements {
			if repos[e.ID] == nil {
				repos[e.ID], comps[e.ID] = map[domain.RepositoryName]bool{}, map[domain.ComponentKey]bool{}
			}
			repos[e.ID][u.Repository] = true
		}
		for _, c := range u.Components {
			for _, e := range c.Requirements {
				if repos[e.ID] == nil {
					repos[e.ID], comps[e.ID] = map[domain.RepositoryName]bool{}, map[domain.ComponentKey]bool{}
				}
				repos[e.ID][u.Repository] = true
				comps[e.ID][c.Key] = true
			}
		}
	}
	out := []BenchmarkCase{}
	for id := range repos {
		bc := BenchmarkCase{ID: id, Repositories: []domain.RepositoryName{}, Components: []domain.ComponentKey{}}
		for r := range repos[id] {
			bc.Repositories = append(bc.Repositories, r)
		}
		for c := range comps[id] {
			bc.Components = append(bc.Components, c)
		}
		sort.Slice(bc.Repositories, func(i, j int) bool { return bc.Repositories[i] < bc.Repositories[j] })
		sort.Slice(bc.Components, func(i, j int) bool { return bc.Components[i] < bc.Components[j] })
		out = append(out, bc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// SampleBenchmarkCases picks up to n cases deterministically: order by a stable hash of the ID, take n, restore ID order.
// n <= 0 or n >= len(cases) returns every case. The result carries ground truth, so only the operator should see it.
func SampleBenchmarkCases(cases []BenchmarkCase, n int) []BenchmarkCase {
	if n <= 0 || n >= len(cases) {
		return cases
	}
	picked := append([]BenchmarkCase(nil), cases...)
	sort.Slice(picked, func(i, j int) bool {
		return fnvID(picked[i].ID) < fnvID(picked[j].ID)
	})
	picked = picked[:n]
	sort.Slice(picked, func(i, j int) bool { return picked[i].ID < picked[j].ID })
	return picked
}

func fnvID(id domain.RequirementID) uint32 {
	h := fnv.New32a()
	h.Write([]byte(id))
	return h.Sum32()
}

// HideRequirement returns the Units with every history entry for id removed, leaving the input untouched.
func HideRequirement(units []MapUnit, id domain.RequirementID) []MapUnit {
	return HideRequirements(units, func(other domain.RequirementID) bool { return other == id })
}

// HideRequirements returns the Units with every history entry hidden reports removed, leaving the input untouched.
func HideRequirements(units []MapUnit, hidden func(domain.RequirementID) bool) []MapUnit {
	drop := func(es []domain.RequirementEntry) []domain.RequirementEntry {
		out := []domain.RequirementEntry{}
		for _, e := range es {
			if !hidden(e.ID) {
				out = append(out, e)
			}
		}
		return out
	}
	out := make([]MapUnit, len(units))
	for i, u := range units {
		u.Requirements = drop(u.Requirements)
		u.Components = append([]domain.Component(nil), u.Components...)
		for j := range u.Components {
			u.Components[j].Requirements = drop(u.Components[j].Requirements)
		}
		out[i] = u
	}
	return out
}

// ScoreDiscovery compares an answer with a case; empty truth or answer gives zero for the affected ratio.
func ScoreDiscovery(c BenchmarkCase, a DiscoveryAnswer) CaseScore {
	return CaseScore{ID: c.ID, Repositories: score(c.Repositories, a.Repositories), Components: score(c.Components, a.Components)}
}

func score[T ~string](truth, answer []T) Score {
	in := map[T]bool{}
	for _, t := range truth {
		in[t] = true
	}
	s := Score{Found: []string{}, Missed: []string{}, Added: []string{}}
	seen := map[T]bool{}
	for _, a := range answer {
		if seen[a] {
			continue
		}
		seen[a] = true
		if in[a] {
			s.Found = append(s.Found, string(a))
		} else {
			s.Added = append(s.Added, string(a))
		}
	}
	for _, t := range truth {
		if !seen[t] {
			s.Missed = append(s.Missed, string(t))
		}
	}
	sort.Strings(s.Found)
	sort.Strings(s.Missed)
	sort.Strings(s.Added)
	if len(truth) > 0 {
		s.Recall = float64(len(s.Found)) / float64(len(truth))
	}
	if n := len(s.Found) + len(s.Added); n > 0 {
		s.Precise = float64(len(s.Found)) / float64(n)
	}
	return s
}
