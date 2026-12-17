package core

import (
	"path"
	"sort"

	"github.com/rcmendes/atlas/internal/domain"
)

// LinkTopicGrants adds the Topic grants of Topic ACL files to the Units they name, as Inferred Publishes / Consumes
// entries joined on the Topic: a Unit that writes a Topic publishes it, a Unit that reads it consumes it. A grant
// names its Unit by the text a Convention rule's placeholder matched, which may come from a Repository other than the
// Unit's. Only Services deploy, so only Services are candidates: a Library never receives a grant, whatever its name. A name
// matches the Services with that Display name, else the Services whose key ends in it. Only a name that
// matches exactly one Service links: an unmatched name, and an ambiguous one that matches several, link nothing and are
// returned sorted so the scan can report them. A directed entry replaces the undirected deployment entry of the
// same Topic. The result does not depend on the order of grants, and each touched Unit's Fingerprint is recomputed.
func LinkTopicGrants(units []MapUnit, grants []domain.TopicGrant) (unmatched, ambiguous []string) {
	byName := map[string][]int{}
	byFolder := map[string][]int{}
	for i, u := range units {
		if u.Kind != domain.Service {
			continue
		}
		byName[u.DisplayName] = append(byName[u.DisplayName], i)
		byFolder[path.Base(string(u.Key))] = append(byFolder[path.Base(string(u.Key))], i)
	}
	gs := append([]domain.TopicGrant(nil), grants...)
	sort.SliceStable(gs, func(i, j int) bool {
		a, b := gs[i], gs[j]
		if a.Source.Repository != b.Source.Repository {
			return a.Source.Repository < b.Source.Repository
		}
		if a.Source.Location != b.Source.Location {
			return a.Source.Location < b.Source.Location
		}
		if a.Unit != b.Unit {
			return a.Unit < b.Unit
		}
		if a.Topic != b.Topic {
			return a.Topic < b.Topic
		}
		return a.Direction < b.Direction
	})
	type entry struct {
		unit      int
		topic     string
		direction domain.Direction
	}
	linked := map[entry]bool{}
	touched := map[int]bool{}
	unmatchedSet, ambiguousSet := map[string]bool{}, map[string]bool{}
	for _, g := range gs {
		candidates := byName[g.Unit]
		if len(candidates) == 0 {
			candidates = byFolder[g.Unit]
		}
		switch len(candidates) {
		case 0:
			unmatchedSet[g.Unit] = true
			continue
		case 1:
		default:
			ambiguousSet[g.Unit] = true
			continue
		}
		e := entry{candidates[0], g.Topic, g.Direction}
		if linked[e] {
			continue
		}
		linked[e] = true
		touched[e.unit] = true
		src := g.Source
		u := &units[e.unit]
		u.PublishesConsumes = append(u.PublishesConsumes, TopicRelationship{Name: g.Topic, Provenance: domain.Inferred,
			Direction: g.Direction, JoinKey: domain.JoinTopic, Source: &src})
	}
	for i := range touched {
		u := &units[i]
		directed := map[string]bool{}
		for _, r := range u.PublishesConsumes {
			if r.Direction != "" {
				directed[r.Name] = true
			}
		}
		kept := u.PublishesConsumes[:0]
		for _, r := range u.PublishesConsumes {
			if r.Direction == "" && directed[r.Name] {
				continue
			}
			kept = append(kept, r)
		}
		u.PublishesConsumes = kept
		sort.Slice(u.PublishesConsumes, func(a, b int) bool {
			x, y := u.PublishesConsumes[a], u.PublishesConsumes[b]
			if x.Name != y.Name {
				return x.Name < y.Name
			}
			return x.Direction < y.Direction
		})
		u.Fingerprint = fingerprint(*u)
	}
	for n := range unmatchedSet {
		unmatched = append(unmatched, n)
	}
	for n := range ambiguousSet {
		ambiguous = append(ambiguous, n)
	}
	sort.Strings(unmatched)
	sort.Strings(ambiguous)
	return unmatched, ambiguous
}
