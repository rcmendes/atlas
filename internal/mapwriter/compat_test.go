package mapwriter_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/mapwriter"
)

// A Map written before Entry point links existed reads and writes back byte-identical.
func TestOlderMapRoundTripsByteIdentical(t *testing.T) {
	dir := t.TempDir()
	repos := []mapwriter.Repository{{Name: "acme/orders", DefaultBranch: "main", SHA: "abc"}}
	src := domain.Source{Repository: "acme/orders", SHA: "abc", Extractor: "openapi", Location: "api/openapi.yaml"}
	if err := mapwriter.Write(dir, repos, nil, nil); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "map.json"))
	m, ok := mapwriter.Read(dir)
	if !ok {
		t.Fatal("older map unreadable")
	}
	if err := mapwriter.Write(dir, m.Repositories, m.Units, m.History); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "map.json"))
	if string(before) != string(after) {
		t.Fatalf("round trip changed map.json:\n%s\n%s", before, after)
	}
	// None of the new optional fields appear when unset.
	raw, _ := json.Marshal(struct {
		R domain.RequirementEntry
		E domain.EntryPoint
		S domain.Source
	}{domain.RequirementEntry{ID: "P-1"}, domain.EntryPoint{Name: "x", Source: src}, src})
	for _, k := range []string{`"url"`, `"hint"`, `"line"`, `"interface"`, `"webBase"`} {
		if strings.Contains(string(raw), k) {
			t.Errorf("unset field %s serialised: %s", k, raw)
		}
	}
}

// A Map written before Publishes / Consumes had a direction holds only a name and provenance per Topic: it still
// loads, and writing it back keeps the entry and adds none of the new fields. The write-back is not compared byte
// for byte with the old file: the old text was hand-written, not produced by Write.
func TestMapInTheOldPublishesConsumesShapeStillLoads(t *testing.T) {
	dir := t.TempDir()
	old := `{"repositories":[],"units":[{"key":"acme/orders","displayName":"orders","kind":"Service","repository":"acme/orders","path":"",
"publishesConsumes":[{"name":"orders.events","provenance":"Inferred"}]}],"requirementHistory":null,"externalSystems":[]}`
	if err := os.WriteFile(filepath.Join(dir, "map.json"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	m, ok := mapwriter.Read(dir)
	if !ok || len(m.Units) != 1 {
		t.Fatalf("old map unreadable: %v %+v", ok, m)
	}
	got := m.Units[0].PublishesConsumes
	if len(got) != 1 || got[0].Name != "orders.events" || got[0].Provenance != domain.Inferred || got[0].Direction != "" || got[0].JoinKey != "" || got[0].Source != nil {
		t.Fatalf("old entry read as %+v", got)
	}
	if err := mapwriter.Write(dir, m.Repositories, m.Units, m.History); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{`"direction"`, `"joinKey"`} {
		if strings.Contains(string(raw), k) {
			t.Errorf("an undirected entry serialised %s:\n%s", k, raw)
		}
	}
	if !strings.Contains(string(raw), `"name": "orders.events"`) {
		t.Errorf("rewritten map lost the old entry:\n%s", raw)
	}
}
