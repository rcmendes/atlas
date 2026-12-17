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
//
// Configuration annotates what source evidences and never changes it. For a Unit that a Topic ACL names (LinkTopicGrants
// gave it Inferred grant entries), an entry found in source is confirmed when a grant lists its Topic in the same
// direction, which replaces the Inferred entry of that grant, and is a mismatch when none does. A typed entry is
// compared on the Topics its use names; one that names none, and a Unit no ACL names, get no annotation.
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
	type found struct {
		src    domain.Source
		topics []string
	}
	add := map[int]map[entry]found{}
	put := func(i int, e entry, src domain.Source, topics []string) {
		if add[i] == nil {
			add[i] = map[entry]found{}
		}
		cur, ok := add[i][e]
		if !ok || srcBefore(src, cur.src) {
			cur.src = src
		}
		cur.topics = appendNew(cur.topics, topics...)
		add[i][e] = cur
	}
	// the Topic grants of each Unit, as LinkTopicGrants left them: directed Inferred entries joined on the Topic
	granted := make([]map[[2]string]bool, len(units))
	for i, u := range units {
		for _, r := range u.PublishesConsumes {
			if r.Provenance == domain.Inferred && r.Direction != "" && r.JoinKey == domain.JoinTopic {
				if granted[i] == nil {
					granted[i] = map[[2]string]bool{}
				}
				granted[i][[2]string{r.Name, string(r.Direction)}] = true
			}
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
				put(i, entry{x.name, x.dir, domain.JoinMessageType}, x.src, x.topics)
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
			put(c.unit, entry{c.name, c.dir, domain.JoinTopic}, c.src, []string{c.name})
		}
	}
	touched := make([]int, 0, len(add))
	for i := range add {
		touched = append(touched, i)
	}
	sort.Ints(touched)
	for _, i := range touched {
		u := &units[i]
		// source evidence wins over the grant it confirms: the Extracted entry replaces the Inferred one
		kept := u.PublishesConsumes[:0]
		for _, r := range u.PublishesConsumes {
			if r.Provenance == domain.Inferred && r.JoinKey == domain.JoinTopic && r.Direction != "" {
				if f, ok := add[i][entry{r.Name, r.Direction, domain.JoinTopic}]; ok && configStatus(granted[i], r.Direction, f.topics) == domain.ConfigConfirmed {
					continue
				}
			}
			kept = append(kept, r)
		}
		u.PublishesConsumes = kept
		have := map[entry]bool{}
		for _, r := range u.PublishesConsumes {
			have[entry{r.Name, r.Direction, r.JoinKey}] = true
		}
		directed := map[string]bool{}
		for e, f := range add[i] {
			if have[e] {
				continue
			}
			src := f.src
			u.PublishesConsumes = append(u.PublishesConsumes, TopicRelationship{Name: e.name, Provenance: domain.Extracted,
				Direction: e.dir, JoinKey: e.join, Source: &src, Configuration: configStatus(granted[i], e.dir, f.topics)})
		}
		for _, r := range u.PublishesConsumes {
			if r.Direction != "" {
				directed[r.Name] = true
			}
		}
		kept = u.PublishesConsumes[:0]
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

// configStatus compares the Topics a source use names with the grants of its Unit in one direction. A Unit without
// grants is not named by any ACL, and a use without Topics has nothing to compare: both are unannotated.
func configStatus(grants map[[2]string]bool, dir domain.Direction, topics []string) domain.ConfigStatus {
	if len(grants) == 0 || len(topics) == 0 {
		return ""
	}
	for _, t := range topics {
		if grants[[2]string{t, string(dir)}] {
			return domain.ConfigConfirmed
		}
	}
	return domain.ConfigMismatch
}
