package tauri_test

import (
	"testing"

	"github.com/apoema/atlas/internal/adapters/tauri"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

func unit(key, path string) domain.UnitFact {
	return domain.UnitFact{UnitKey: domain.UnitKey(key), Path: path, DisplayName: path, Kind: domain.Library, Provenance: domain.Extracted, Source: domain.Source{Repository: "acme/r"}}
}

var prior = []domain.UnitFact{unit("acme/r/desktop", "desktop"), unit("acme/r/web", "web")}

func extract(t *testing.T, conf string) []domain.UnitFact {
	t.Helper()
	v := ports.FileTree{Repo: "acme/r", Rev: "abc", Tree: map[string]string{"desktop/src-tauri/tauri.conf.json": conf}}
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
