package core

import (
	"sort"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
)

// maxPinDepth bounds inheritance chains and ${property} indirection, so a cycle ends as unresolved.
const maxPinDepth = 16

// pinIndex holds every PinScope of the Workspace by ID. It is built from all Repositories before any Pin is
// resolved, and a duplicate ID goes to the lowest Unit key, so the result never depends on scan order.
type pinIndex map[string]domain.PinScope

func newPinIndex(byKey map[domain.UnitKey][]domain.UnitFact) pinIndex {
	keys := make([]domain.UnitKey, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	ix := pinIndex{}
	for _, k := range keys {
		removed := false
		for _, f := range byKey[k] {
			removed = removed || f.Removed
		}
		if removed {
			continue
		}
		for _, f := range byKey[k] {
			for _, s := range f.PinScopes {
				if _, dup := ix[s.ID]; !dup {
					ix[s.ID] = s
				}
			}
		}
	}
	return ix
}

// pinOf returns the Pin of d. A Dependency whose manifest states its Pin keeps it; one that inherits it is resolved
// through its PinScope chain, and when no scope in the Workspace supplies it the Pin is empty and unresolved is true.
func (ix pinIndex) pinOf(d domain.Dependency) (pin string, unresolved bool) {
	if d.Pin != "" || d.PinScope == "" {
		return d.Pin, false
	}
	expr, from, imported := d.PinExpr, d.PinScope, false
	if expr == "" {
		var ok bool
		if expr, from, imported, ok = ix.managed(d.PinScope, d.Name, 0); !ok {
			return "", true
		}
	}
	declared := d.PinScope
	if imported {
		// a bill of materials is built on its own, so the importing pom's properties never reach it
		declared = ""
	}
	if v, ok := ix.expand(declared, from, expr); ok {
		return v, false
	}
	return "", true
}

// managed finds the version expression a scope chain manages for a dependency name, in Maven's order: a scope's own
// management, then what it inherits from its parent (which applies the parent's own imports in turn), then the bills
// of materials it imports itself. It also returns the scope that defined the expression, and whether it came through
// an import.
func (ix pinIndex) managed(id, name string, depth int) (expr, from string, imported, ok bool) {
	if depth >= maxPinDepth {
		return "", "", false, false
	}
	s, found := ix[id]
	if !found {
		return "", "", false, false
	}
	if v := s.Managed[name]; v != "" {
		return v, id, false, true
	}
	if s.Parent != "" {
		if v, f, imp, ok := ix.managed(s.Parent, name, depth+1); ok {
			return v, f, imp, true
		}
	}
	for _, bom := range s.Imports {
		if v, f, _, ok := ix.managed(bom, name, depth+1); ok {
			return v, f, true, true
		}
	}
	return "", "", false, false
}

// property looks a property up the chain of one scope, own definition first.
func (ix pinIndex) property(id, name string) (string, bool) {
	for depth := 0; depth < maxPinDepth; depth++ {
		s, found := ix[id]
		if !found {
			return "", false
		}
		if v, ok := s.Props[name]; ok {
			return v, true
		}
		if s.Parent == "" {
			return "", false
		}
		id = s.Parent
	}
	return "", false
}

// expand turns expr into a plain version. A ${property} is read from the scope the Dependency was declared in first,
// so a child's value overrides an inherited one (declared is empty for a bill of materials, which is built on its own),
// then from the scope that defined the expression. Text that still
// holds a placeholder after that, or a placeholder nothing in the Workspace defines, is unresolved.
func (ix pinIndex) expand(declared, defined, expr string) (string, bool) {
	for depth := 0; depth < maxPinDepth; depth++ {
		name, ok := strings.CutPrefix(expr, "${")
		if !ok || !strings.HasSuffix(name, "}") {
			return expr, !strings.Contains(expr, "${") && expr != ""
		}
		name = strings.TrimSuffix(name, "}")
		v, found := ix.property(declared, name)
		if !found {
			v, found = ix.property(defined, name)
		}
		if !found {
			return "", false
		}
		expr = strings.TrimSpace(v)
	}
	return "", false
}
