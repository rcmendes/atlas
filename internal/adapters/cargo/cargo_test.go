package cargo_test

import (
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/cargo"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/testutil"
)

func view(tree map[string]string) testutil.FileTree {
	return testutil.FileTree{Repo: "acme/orders", Rev: "abc123", Tree: tree}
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
		Source:   domain.Source{Repository: "acme/orders", SHA: "abc123", Extractor: "cargo", Location: "Cargo.toml"},
		Provides: []domain.Interface{{Kind: domain.Package, Name: "orders-api", Provenance: domain.Extracted, Source: domain.Source{Repository: "acme/orders", SHA: "abc123", Extractor: "cargo", Location: "Cargo.toml"}}},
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

const wsRoot = "[workspace]\nmembers = [\"crates/*\"]\nexclude = [\"crates/skip\"]\n[workspace.dependencies]\nserde = \"1.0\"\n"

func TestWorkspaceMembersBecomeComponentsOfOneUnit(t *testing.T) {
	got, err := cargo.Extractor{}.Extract(view(map[string]string{
		"Cargo.toml":                wsRoot,
		"crates/billing/Cargo.toml": "[package]\nname = \"billing\"\n[dependencies]\nserde = { workspace = true }\n",
		"crates/api/Cargo.toml":     "[package]\nname = \"api\"\n[dependencies]\nbilling = { path = \"../billing\" }\n",
		"crates/skip/Cargo.toml":    "[package]\nname = \"skip\"\n",
	}), nil)
	if err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	var unit, skip domain.UnitFact
	for _, f := range got {
		if f.UnitKey == "acme/orders" {
			unit = f
		} else {
			skip = f
		}
	}
	if unit.DisplayName != "orders" || skip.UnitKey != "acme/orders/crates/skip" {
		t.Fatalf("%+v %+v", unit, skip)
	}
	if len(unit.Components) != 2 || unit.Components[0].Key != "acme/orders/crates/api" ||
		unit.Components[1].Key != "acme/orders/crates/billing" || unit.Components[1].Path != "crates/billing" {
		t.Fatalf("%+v", unit.Components)
	}
	var serde, path domain.Dependency
	for _, d := range unit.Dependencies {
		if d.Name == "serde" {
			serde = d
		} else {
			path = d
		}
	}
	if serde.Pin != "1.0" || serde.Component != "acme/orders/crates/billing" || path.Kind != domain.PathDependency || path.Name != "billing" {
		t.Fatalf("%+v", unit.Dependencies)
	}
	// The virtual workspace root publishes no crate itself; its member crates are the Unit's provided packages.
	var provided []string
	for _, in := range unit.Provides {
		provided = append(provided, in.Name)
	}
	if !reflect.DeepEqual(provided, []string{"api", "billing"}) || unit.Provides[0].Kind != domain.Package {
		t.Fatalf("%+v", unit.Provides)
	}
	if len(skip.Provides) != 1 || skip.Provides[0].Name != "skip" {
		t.Fatalf("%+v", skip.Provides)
	}
}

func TestGitDependencyKeepsURLTagAndRenamedPackage(t *testing.T) {
	got, _ := cargo.Extractor{}.Extract(view(map[string]string{
		"Cargo.toml": "[package]\nname = \"a\"\n[dependencies]\nbc = { git = \"git@github.com:acme/billing.git\", tag = \"v1.2.0\", package = \"billing-client\" }\n",
	}), nil)
	want := domain.Dependency{Name: "billing-client", Kind: domain.GitDependency, GitURL: "git@github.com:acme/billing.git", Pin: "v1.2.0",
		Source: domain.Source{Repository: "acme/orders", SHA: "abc123", Extractor: "cargo", Location: "Cargo.toml"}}
	if len(got) != 1 || !reflect.DeepEqual(got[0].Dependencies, []domain.Dependency{want}) {
		t.Fatalf("%+v", got)
	}
}

func TestVendoredManifestsAreSkipped(t *testing.T) {
	got, err := cargo.Extractor{}.Extract(ports.Filtered(view(map[string]string{
		"target/pkg/Cargo.toml":     "[package]\nname = \"built\"\n",
		"vendor/dep/Cargo.toml":     "[package]\nname = \"vendored\"\n",
		"node_modules/x/Cargo.toml": "[package]\nname = \"nm\"\n",
	}), nil), nil)
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}
