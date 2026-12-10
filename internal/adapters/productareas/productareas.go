// Package productareas reads the product areas of a Knowledge repository from docs/product/areas/<area>.
package productareas

import (
	"sort"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

const root = "docs/product/areas"

// Read returns the direct child folders of docs/product/areas, sorted by area name.
func Read(v ports.RepositoryView) []domain.ProductArea {
	seen := map[string]bool{}
	for _, file := range v.Files() {
		rest, ok := strings.CutPrefix(file, root+"/")
		if !ok {
			continue
		}
		area, _, nested := strings.Cut(rest, "/")
		if !nested || area == "" || strings.HasPrefix(area, ".") {
			continue
		}
		seen[area] = true
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]domain.ProductArea, 0, len(names))
	for _, name := range names {
		out = append(out, domain.ProductArea{Name: name, Source: ports.Source(v, "product-areas", root+"/"+name)})
	}
	return out
}
