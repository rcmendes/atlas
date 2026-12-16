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

func TestUnresolvedPinsAreWrittenToMapJSONAndMarkedOnTheUnitPage(t *testing.T) {
	dir := t.TempDir()
	u := core.MapUnit{Key: "acme/orders", DisplayName: "orders", Kind: domain.Service, Repository: "acme/orders",
		DependsOn:         []core.DependsOn{{To: "acme/shop/client", PinUnresolved: true}},
		ExternalLibraries: []core.ExternalLibrary{{Name: "org.third:lib", PinUnresolved: true}},
		UnresolvedUses:    []core.UnresolvedUse{{Name: "com.acme:ghost", PinUnresolved: true}}}
	if err := mapwriter.Write(dir, []mapwriter.Repository{{Name: "acme/orders", DefaultBranch: "main", SHA: "abc"}}, []core.MapUnit{u}, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), `"pinUnresolved": true`); n != 3 {
		t.Errorf("map.json holds %d pinUnresolved flags, want 3 (DependsOn, ExternalLibrary, UnresolvedUse):\n%s", n, raw)
	}
	page, err := os.ReadFile(filepath.Join(dir, "units", mapwriter.UnitFile(u.Key)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"`acme/shop/client` pin `` (pin unresolved)", "org.third:lib `` (pin unresolved)", "com.acme:ghost `` (pin unresolved)"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("unit page lacks %q:\n%s", want, page)
		}
	}
	m, ok := mapwriter.Read(dir)
	if !ok || !m.Units[0].DependsOn[0].PinUnresolved || !m.Units[0].ExternalLibraries[0].PinUnresolved || !m.Units[0].UnresolvedUses[0].PinUnresolved {
		t.Errorf("pinUnresolved did not round trip: %v %+v", ok, m)
	}
}
