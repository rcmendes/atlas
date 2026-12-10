package core

import (
	"slices"
	"sort"

	"github.com/rcmendes/atlas/internal/domain"
)

// ApplyAliases keeps the old keys of moved Units and Components. prev is the previous Map: a Unit keeps the aliases
// it had; a new key whose old Unit vanished and has the same display name and kind gets the old key as an alias.
// Components do the same within their Unit.
// shortcut: moves are matched by display name (and kind), so a move combined with a rename is a new key; use a Descriptor name to bridge it.
func ApplyAliases(prev, units []MapUnit) {
	now := map[domain.UnitKey]bool{}
	for _, u := range units {
		now[u.Key] = true
	}
	old := map[domain.UnitKey]MapUnit{}
	var vanished []MapUnit
	for _, p := range prev {
		old[p.Key] = p
		if !now[p.Key] {
			vanished = append(vanished, p)
		}
	}
	sort.Slice(vanished, func(i, j int) bool { return vanished[i].Key < vanished[j].Key })
	used := map[domain.UnitKey]bool{}
	for i := range units {
		u := &units[i]
		p, known := old[u.Key]
		if !known {
			for _, v := range vanished {
				if !used[v.Key] && v.DisplayName == u.DisplayName && v.Kind == u.Kind {
					used[v.Key], p, known = true, v, true
					u.Aliases = append(u.Aliases, v.Key)
					break
				}
			}
		}
		if !known {
			continue
		}
		u.Aliases = slices.Compact(slices.Sorted(slices.Values(append(u.Aliases, p.Aliases...))))
		u.Aliases = slices.DeleteFunc(u.Aliases, func(k domain.UnitKey) bool { return k == u.Key })
		aliasComponents(p.Components, u.Components)
	}
}

func aliasComponents(prev, comps []domain.Component) {
	now := map[domain.ComponentKey]bool{}
	for _, c := range comps {
		now[c.Key] = true
	}
	old := map[domain.ComponentKey]domain.Component{}
	var vanished []domain.Component
	for _, p := range prev {
		old[p.Key] = p
		if !now[p.Key] {
			vanished = append(vanished, p)
		}
	}
	used := map[domain.ComponentKey]bool{}
	for i := range comps {
		c := &comps[i]
		p, known := old[c.Key]
		if !known {
			for _, v := range vanished {
				if !used[v.Key] && v.DisplayName == c.DisplayName {
					used[v.Key], p, known = true, v, true
					c.Aliases = append(c.Aliases, v.Key)
					break
				}
			}
		}
		if !known {
			continue
		}
		c.Aliases = slices.Compact(slices.Sorted(slices.Values(append(c.Aliases, p.Aliases...))))
		c.Aliases = slices.DeleteFunc(c.Aliases, func(k domain.ComponentKey) bool { return k == c.Key })
	}
}
