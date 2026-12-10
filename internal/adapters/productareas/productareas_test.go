package productareas_test

import (
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/productareas"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/testutil"
)

func TestReadsProductAreasFromDirectFolders(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/hub", Rev: "abc", Tree: map[string]string{
		"docs/product/areas/README.md":                        "# Areas\n",
		"docs/product/areas/scheduling/spec.md":               "# Scheduling\n",
		"docs/product/areas/discovery-portal/acceptance.md":   "# Portal\n",
		"docs/product/areas/discovery-portal/deep/details.md": "# Details\n",
		"docs/product/areas/.hidden/spec.md":                  "# Hidden\n",
		"docs/product/areas.md":                               "# Not a folder\n",
		"docs/adr/scheduling.md":                              "# Not an area\n",
	}}
	got := productareas.Read(v)
	want := []domain.ProductArea{
		{Name: "discovery-portal", Source: domain.Source{Repository: "acme/hub", SHA: "abc", Extractor: "product-areas", Location: "docs/product/areas/discovery-portal"}},
		{Name: "scheduling", Source: domain.Source{Repository: "acme/hub", SHA: "abc", Extractor: "product-areas", Location: "docs/product/areas/scheduling"}},
	}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestNoProductAreasYieldsNothing(t *testing.T) {
	if got := productareas.Read(testutil.FileTree{Tree: map[string]string{"GLOSSARY.md": ""}}); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}
