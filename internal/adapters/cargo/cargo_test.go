package cargo_test

import (
	"reflect"
	"testing"

	"github.com/apoema/atlas/internal/adapters/cargo"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

func view(tree map[string]string) ports.FileTree {
	return ports.FileTree{Repo: "acme/orders", Rev: "abc123", Tree: tree}
}

func TestSingleCrateYieldsOneExtractedUnit(t *testing.T) {
	var x ports.Extractor = cargo.Extractor{}
	got, err := x.Extract(view(map[string]string{
		"Cargo.toml": "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n",
		"src/lib.rs": "",
	}), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.UnitFact{{
		UnitKey: "acme/orders", Path: "", DisplayName: "orders-api", Kind: domain.Library, Provenance: domain.Extracted,
		Source: domain.Source{Repository: "acme/orders", SHA: "abc123", Extractor: "cargo", Location: "Cargo.toml"},
	}}
	if x.Stage() != ports.Structure || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v stage %v", got, x.Stage())
	}
}

func TestSubfolderCrateKeyedByPathAndBinaryIsTool(t *testing.T) {
	got, err := cargo.Extractor{}.Extract(view(map[string]string{
		"tools/cli/Cargo.toml":  "[package]\nname = \"orders-cli\"\n",
		"tools/cli/src/main.rs": "fn main(){}",
	}), nil)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	if got[0].UnitKey != "acme/orders/tools/cli" || got[0].Path != "tools/cli" || got[0].Kind != domain.Tool {
		t.Fatalf("%+v", got[0])
	}
}

func TestNoCargoTomlYieldsNothing(t *testing.T) {
	got, err := cargo.Extractor{}.Extract(view(map[string]string{"README.md": ""}), nil)
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

func TestInvalidTomlIsAnError(t *testing.T) {
	if _, err := (cargo.Extractor{}).Extract(view(map[string]string{"Cargo.toml": "[package"}), nil); err == nil {
		t.Fatal("want error")
	}
}
