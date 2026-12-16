package core

import (
	"sort"

	"github.com/rcmendes/atlas/internal/domain"
)

// LinkMessageTypes adds the Publishes / Consumes Relationships that source code evidences (ADR-0017). A Unit that
// publishes a Message type and a different Unit that consumes it are joined on the Message type, whatever Topic
// each side names or leaves to configuration no source names. A use that has no such counterpart, and a use of an
// untyped message on a Topic its source names by a literal, fall back to the Topic: it is a relationship when a
// different Unit uses that Topic in the other direction, as source or as a Topic ACL grant (see LinkTopicGrants,
// which runs first). A Message type or Topic with no counterpart in the Workspace makes no Relationship. Entries are
// Extracted, directed, and carry the use's first source location; a directed entry replaces the undirected
// deployment entry of the same Topic. The result does not depend on the order of Units, and each touched Unit's
// Fingerprint is recomputed.
func LinkMessageTypes(units []MapUnit) {
	type use struct {
		name   string
		dir    domain.Direction
		src    domain.Source
		topics []string
		typed  bool
	}
	// first use of each (type or topic, direction) per Unit, with the Topics a typed use names
	perUnit := make([]map[[3]string]*use, len(units))
	for i, u := range units {
		perUnit[i] = map[[3]string]*use{}
		for _, f := range u.Facts {
			for _, x := range f.Uses {
				if x.Kind != domain.MessageUse && x.Kind != domain.TopicUse {
					continue
				}
				dir := x.Direction
				if dir == "" {
					dir = domain.Consumes
				}
				k := [3]string{string(x.Kind), x.Name, string(dir)}
				cur := perUnit[i][k]
				if cur == nil {
					cur = &use{name: x.Name, dir: dir, src: x.Source, typed: x.Kind == domain.MessageUse}
					perUnit[i][k] = cur
				} else if srcBefore(x.Source, cur.src) {
					cur.src = x.Source
				}
				cur.topics = appendNew(cur.topics, x.Topics...)
			}
		}
	}
	opposite := func(d domain.Direction) domain.Direction {
		if d == domain.Publishes {
			return domain.Consumes
		}
		return domain.Publishes
	}
	// units by (Message type, direction), and by (Topic, direction) from every Topic source
	typeUnits := map[[2]string]map[int]bool{}
	mark := func(m map[[2]string]map[int]bool, name string, d domain.Direction, i int) {
		k := [2]string{name, string(d)}
		if m[k] == nil {
			m[k] = map[int]bool{}
		}
		m[k][i] = true
	}
	for i := range units {
		for _, x := range perUnit[i] {
			if x.typed {
				mark(typeUnits, x.name, x.dir, i)
			}
		}
	}
	otherThan := func(set map[int]bool, i int) bool {
		for j := range set {
			if j != i {
				return true
			}
		}
		return false
	}
	type entry struct {
		name string
		dir  domain.Direction
		join domain.JoinKey
	}
	add := map[int]map[entry]domain.Source{}
	put := func(i int, e entry, src domain.Source) {
		if add[i] == nil {
			add[i] = map[entry]domain.Source{}
		}
		if cur, ok := add[i][e]; !ok || srcBefore(src, cur) {
			add[i][e] = src
		}
	}
	type topicCand struct {
		unit int
		name string
		dir  domain.Direction
		src  domain.Source
	}
	var cands []topicCand
	topicUnits := map[[2]string]map[int]bool{}
	for i := range units {
		for _, x := range perUnit[i] {
			joined := false
			if x.typed {
				joined = otherThan(typeUnits[[2]string{x.name, string(opposite(x.dir))}], i)
			}
			switch {
			case joined:
				put(i, entry{x.name, x.dir, domain.JoinMessageType}, x.src)
			case x.typed:
				for _, t := range x.topics {
					cands = append(cands, topicCand{i, t, x.dir, x.src})
					mark(topicUnits, t, x.dir, i)
				}
			default:
				cands = append(cands, topicCand{i, x.name, x.dir, x.src})
				mark(topicUnits, x.name, x.dir, i)
			}
		}
		for _, r := range units[i].PublishesConsumes {
			if r.Direction != "" && r.JoinKey == domain.JoinTopic {
				mark(topicUnits, r.Name, r.Direction, i)
			}
		}
	}
	for _, c := range cands {
		if otherThan(topicUnits[[2]string{c.name, string(opposite(c.dir))}], c.unit) {
			put(c.unit, entry{c.name, c.dir, domain.JoinTopic}, c.src)
		}
	}
	touched := make([]int, 0, len(add))
	for i := range add {
		touched = append(touched, i)
	}
	sort.Ints(touched)
	for _, i := range touched {
		u := &units[i]
		have := map[entry]bool{}
		for _, r := range u.PublishesConsumes {
			have[entry{r.Name, r.Direction, r.JoinKey}] = true
		}
		directed := map[string]bool{}
		for e, src := range add[i] {
			if have[e] {
				continue
			}
			src := src
			u.PublishesConsumes = append(u.PublishesConsumes, TopicRelationship{Name: e.name, Provenance: domain.Extracted,
				Direction: e.dir, JoinKey: e.join, Source: &src})
		}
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
			if x.Direction != y.Direction {
				return x.Direction < y.Direction
			}
			return x.JoinKey < y.JoinKey
		})
		u.Fingerprint = fingerprint(*u)
	}
}
