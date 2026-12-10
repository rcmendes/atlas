package core

import (
	"reflect"
	"slices"
	"sort"

	"github.com/rcmendes/atlas/internal/domain"
)

type Bundle struct {
	To domain.UnitKey `json:"to"`
}

// signalExtractors state a Unit's kind from a deployment or packaging file; that beats the Library or Tool
// guess of a manifest Extractor, but never a Descriptor.
var signalExtractors = []string{"dockerfile", "tauri"}

// mergeDeploySignals fills Deployments, Bundles and AffectedBy, and lets a deployment signal settle the kind.
func mergeDeploySignals(u *MapUnit, fs []domain.UnitFact) {
	u.Deployments, u.Bundles, u.AffectedBy = []domain.Deployment{}, []Bundle{}, []domain.UnitKey{}
	described, signalled := false, map[domain.UnitKind]bool{}
	for _, f := range fs {
		if f.Kind != "" && f.Provenance == domain.Descriptor {
			described = true
		}
		if f.Kind != "" && f.Provenance == domain.Extracted && slices.Contains(signalExtractors, f.Source.Extractor) {
			signalled[f.Kind] = true
		}
		for _, d := range f.Deployments {
			if !slices.ContainsFunc(u.Deployments, func(x domain.Deployment) bool { return reflect.DeepEqual(x, d) }) {
				u.Deployments = append(u.Deployments, d)
			}
		}
		for _, b := range f.Bundles {
			if !slices.Contains(u.AffectedBy, b.To) {
				u.AffectedBy = append(u.AffectedBy, b.To)
				u.Bundles = append(u.Bundles, Bundle{b.To})
			}
		}
	}
	slices.Sort(u.AffectedBy)
	sort.Slice(u.Bundles, func(i, j int) bool { return u.Bundles[i].To < u.Bundles[j].To })
	if len(signalled) == 1 && !described {
		for k := range signalled {
			u.Kind = k
		}
		// The signal settles the kind, but an Extractor-vs-Extractor dispute stays flagged; Chosen is what the Map shows.
		for i := range u.Conflicts {
			if u.Conflicts[i].Field == "kind" {
				u.Conflicts[i].Chosen = string(u.Kind)
			}
		}
	}
}
