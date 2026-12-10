package tauri_test

import (
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/tauri"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/testutil"
)

func unit(key, path string) domain.UnitFact {
	return domain.UnitFact{UnitKey: domain.UnitKey(key), Path: path, DisplayName: path, Kind: domain.Library, Provenance: domain.Extracted, Source: domain.Source{Repository: "acme/r"}}
}

var prior = []domain.UnitFact{unit("acme/r/desktop", "desktop"), unit("acme/r/web", "web")}

func extract(t *testing.T, conf string) []domain.UnitFact {
	t.Helper()
	v := testutil.FileTree{Repo: "acme/r", Rev: "abc", Tree: map[string]string{"desktop/src-tauri/tauri.conf.json": conf}}
	got, err := tauri.Extractor{}.Extract(v, prior)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestFrontendInAnotherUnitIsBundled(t *testing.T) {
	for _, conf := range []string{`{"build":{"frontendDist":"../../web/dist"}}`, `{"build":{"distDir":"../../web/dist"}}`} {
		got := extract(t, conf)
		if len(got) != 1 || got[0].UnitKey != "acme/r/desktop" || got[0].Kind != domain.App ||
			len(got[0].Bundles) != 1 || got[0].Bundles[0].To != "acme/r/web" {
			t.Fatalf("%s: %+v", conf, got)
		}
	}
}

func TestFrontendInOwnUnitOrUrlIsNotBundled(t *testing.T) {
	for _, conf := range []string{`{"build":{"frontendDist":"../dist"}}`, `{"build":{"frontendDist":"http://localhost:1420"}}`, `{"build":{"frontendDist":"../../../x"}}`, `{}`} {
		got := extract(t, conf)
		if len(got) != 1 || got[0].Kind != domain.App || len(got[0].Bundles) != 0 {
			t.Fatalf("%s: %+v", conf, got)
		}
	}
}

func TestConfWithoutAPriorUnitStatesTheAppItself(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/r", Rev: "abc", Tree: map[string]string{
		"desktop/package.json":               `{"name":"@acme/desktop"}`,
		"desktop/src-tauri/tauri.conf.json":  `{"build":{"frontendDist":"../dist"}}`,
		"spikes/x/src-tauri/tauri.conf.json": `{}`,
	}}
	got, err := tauri.Extractor{}.Extract(v, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	app := got[0]
	if app.UnitKey != "acme/r/desktop" || app.Path != "desktop" || app.DisplayName != "@acme/desktop" || app.Kind != domain.App {
		t.Fatalf("%+v", app)
	}
	// A conf at the Repository root becomes the root Unit.
	root := testutil.FileTree{Repo: "acme/r", Rev: "abc", Tree: map[string]string{"src-tauri/tauri.conf.json": `{}`}}
	got, err = tauri.Extractor{}.Extract(root, nil)
	if err != nil || len(got) != 1 || got[0].UnitKey != "acme/r" || got[0].Path != "" {
		t.Fatalf("%+v %v", got, err)
	}
}
