package core

import (
	"slices"
	"sort"

	"github.com/apoema/atlas/internal/domain"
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
			if !hasDeployment(u.Deployments, d) {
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

// hasDeployment reports whether ds already holds d; Deployment carries name lists, so it is compared
// field by field with Topics and DataStores treated as sets.
func hasDeployment(ds []domain.Deployment, d domain.Deployment) bool {
	for _, cur := range ds {
		if cur.Tool == d.Tool && cur.Unit == d.Unit && cur.Source == d.Source &&
			sameNames(cur.Topics, d.Topics) && sameNames(cur.DataStores, d.DataStores) {
			return true
		}
	}
	return false
}

func sameNames(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	as, bs := slices.Clone(a), slices.Clone(b)
	sort.Strings(as)
	sort.Strings(bs)
	return slices.Equal(as, bs)
}
