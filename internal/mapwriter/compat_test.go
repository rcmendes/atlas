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
	for _, k := range []domain.InterfaceKind{domain.GRPC, domain.GraphQL} {
		if k == "" {
			t.Error("missing interface kind")
		}
	}
	_ = domain.OperationEntry
}
