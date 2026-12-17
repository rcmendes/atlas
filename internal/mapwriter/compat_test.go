package mapwriter_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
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
	for _, k := range []string{`"direction"`, `"joinKey"`, `"configuration"`} {
		if strings.Contains(string(raw), k) {
			t.Errorf("an undirected entry serialised %s:\n%s", k, raw)
		}
	}
	if !strings.Contains(string(raw), `"name": "orders.events"`) {
		t.Errorf("rewritten map lost the old entry:\n%s", raw)
	}
}

// The configuration annotation is additive: a Map holding it reads and writes it back, and an entry without it
// serialises no such field.
func TestMapKeepsTheConfigurationAnnotationOfPublishesConsumesEntries(t *testing.T) {
	dir := t.TempDir()
	src := domain.Source{Repository: "acme/orders", SHA: "abc", Extractor: "jvmmessaging", Location: "Pub.java", Line: 3}
	units := []core.MapUnit{{Key: "acme/orders", DisplayName: "orders", Kind: domain.Service, Repository: "acme/orders",
		PublishesConsumes: []core.TopicRelationship{
			{Name: "a", Provenance: domain.Extracted, Direction: domain.Publishes, JoinKey: domain.JoinTopic, Source: &src, Configuration: domain.ConfigConfirmed},
			{Name: "b", Provenance: domain.Extracted, Direction: domain.Publishes, JoinKey: domain.JoinTopic, Source: &src, Configuration: domain.ConfigMismatch},
			{Name: "c", Provenance: domain.Extracted, Direction: domain.Publishes, JoinKey: domain.JoinTopic, Source: &src}}}}
	if err := mapwriter.Write(dir, nil, units, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), `"configuration"`); n != 2 {
		t.Errorf("map.json has %d configuration fields, want 2 (none on the unannotated entry):\n%s", n, raw)
	}
	m, ok := mapwriter.Read(dir)
	if !ok || len(m.Units) != 1 {
		t.Fatalf("map unreadable: %v", ok)
	}
	var got []domain.ConfigStatus
	for _, r := range m.Units[0].PublishesConsumes {
		got = append(got, r.Configuration)
	}
	if want := []domain.ConfigStatus{domain.ConfigConfirmed, domain.ConfigMismatch, ""}; !reflect.DeepEqual(got, want) {
		t.Errorf("read back configuration = %q, want %q", got, want)
	}
	if err := mapwriter.Write(dir, m.Repositories, m.Units, m.History); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(filepath.Join(dir, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != string(again) {
		t.Errorf("round trip changed map.json:\n%s\n%s", raw, again)
	}
}
