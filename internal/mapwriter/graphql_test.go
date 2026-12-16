package mapwriter_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/mapwriter"
)

func TestUnitPageShowsAGraphQLCallWithItsInterfaceAndAnUnresolvedSchemaUse(t *testing.T) {
	dir := t.TempDir()
	u := core.MapUnit{Key: "acme/web", DisplayName: "web", Kind: domain.Service, Repository: "acme/web",
		Calls:          []core.Call{{To: "acme/orders", Via: "orders/schema.graphqls", Provenance: domain.Extracted, Interface: "src/schema.graphqls"}},
		UnresolvedUses: []core.UnresolvedUse{{Name: "billing/schema.graphqls", Kind: core.GraphQLSchemaKind}}}
	if err := mapwriter.Write(dir, []mapwriter.Repository{{Name: "acme/web", DefaultBranch: "main", SHA: "abc"}}, []core.MapUnit{u}, nil); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "units", mapwriter.UnitFile(u.Key)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- `acme/orders` GraphQL `src/schema.graphqls` (Extracted)", "billing/schema.graphqls (GraphQL schema)"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("unit page lacks %q:\n%s", want, page)
		}
	}
}
