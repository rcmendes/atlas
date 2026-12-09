package core

import (
	"sort"

	"github.com/apoema/atlas/internal/domain"
)

type MapUnit struct {
	Key         domain.UnitKey        `json:"key"`
	DisplayName string                `json:"displayName"`
	Kind        domain.UnitKind       `json:"kind"`
	Repository  domain.RepositoryName `json:"repository"`
	Path        string                `json:"path"`
	Facts       []domain.UnitFact     `json:"facts"`
}

// MergeFacts merges facts by Unit key; Extracted beats Inferred for name and kind. Output order is deterministic.
// shortcut: no Descriptor tier and no conflict flagging yet; add with the Descriptor reader.
func MergeFacts(facts []domain.UnitFact) []MapUnit {
	byKey := map[domain.UnitKey][]domain.UnitFact{}
	for _, f := range facts {
		byKey[f.UnitKey] = append(byKey[f.UnitKey], f)
	}
	units := make([]MapUnit, 0, len(byKey))
	for key, fs := range byKey {
		sort.SliceStable(fs, func(i, j int) bool {
			return fs[i].Provenance == domain.Extracted && fs[j].Provenance != domain.Extracted
		})
		b := fs[0]
		units = append(units, MapUnit{Key: key, DisplayName: b.DisplayName, Kind: b.Kind, Repository: b.Source.Repository, Path: b.Path, Facts: fs})
	}
	sort.Slice(units, func(i, j int) bool { return units[i].Key < units[j].Key })
	return units
}
