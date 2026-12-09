package pub_test

import (
	"reflect"
	"testing"

	"github.com/apoema/atlas/internal/adapters/pub"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/testutil"
)

func extract(t *testing.T, tree map[string]string) []domain.UnitFact {
	t.Helper()
	got, err := pub.Extractor{}.Extract(testutil.FileTree{Repo: "acme/mobile", Rev: "abc", Tree: tree}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestFlutterAppIsAppAndPackageIsLibrary(t *testing.T) {
	got := extract(t, map[string]string{
		"pubspec.yaml":              "name: shop_app\ndependencies:\n  flutter:\n    sdk: flutter\n",
		"lib/main.dart":             "",
		"packages/ui/pubspec.yaml":  "name: shop_ui\ndependencies:\n  flutter:\n    sdk: flutter\n",
		"packages/ui/lib/shop.dart": "",
	})
	if len(got) != 2 || got[1].Kind != domain.App || got[1].UnitKey != "acme/mobile" || got[1].DisplayName != "shop_app" ||
		got[0].Kind != domain.Library || got[0].UnitKey != "acme/mobile/packages/ui" || got[0].Path != "packages/ui" {
		t.Fatalf("%+v", got)
	}
	if len(got[1].Dependencies) != 0 {
		t.Fatalf("sdk dependency must be skipped: %+v", got[1].Dependencies)
	}
	if got[1].Source != (domain.Source{Repository: "acme/mobile", SHA: "abc", Extractor: "pub", Location: "pubspec.yaml"}) {
		t.Fatalf("%+v", got[1].Source)
	}
	for i, want := range []string{"shop_ui", "shop_app"} {
		if got[i].Provides[0].Kind != domain.Package || got[i].Provides[0].Name != want {
			t.Fatalf("%+v", got[i].Provides)
		}
	}
}

func TestGitPathAndRegistryDependencies(t *testing.T) {
	got := extract(t, map[string]string{"pubspec.yaml": `name: shop_app
dependencies:
  acme_core:
    git:
      url: git@github.com:acme/core.git
      ref: v1.2.0
  acme_short:
    git: https://github.com/acme/short.git
  acme_ui:
    path: ../ui
  http: ^1.0.0
  provider:
`})
	src := got[0].Source
	want := []domain.Dependency{
		{Name: "acme_core", Kind: domain.GitDependency, GitURL: "git@github.com:acme/core.git", Pin: "v1.2.0", Source: src},
		{Name: "acme_short", Kind: domain.GitDependency, GitURL: "https://github.com/acme/short.git", Source: src},
		{Name: "acme_ui", Kind: domain.PathDependency, Source: src},
		{Name: "http", Kind: domain.RegistryDependency, Pin: "^1.0.0", Source: src},
		{Name: "provider", Kind: domain.RegistryDependency, Source: src},
	}
	if !reflect.DeepEqual(got[0].Dependencies, want) {
		t.Fatalf("%+v", got[0].Dependencies)
	}
}

func TestNoPubspecYieldsNothingAndInvalidYamlErrors(t *testing.T) {
	if got := extract(t, map[string]string{"README.md": ""}); len(got) != 0 {
		t.Fatal(got)
	}
	if _, err := (pub.Extractor{}).Extract(testutil.FileTree{Repo: "acme/mobile", Tree: map[string]string{"pubspec.yaml": "name: [x"}}, nil); err == nil {
		t.Fatal("want error")
	}
}

func TestVendoredPubspecsAreSkipped(t *testing.T) {
	got, err := pub.Extractor{}.Extract(testutil.FileTree{Repo: "acme/mobile", Rev: "abc", Tree: map[string]string{
		"node_modules/x/pubspec.yaml": "name: x\n",
		"vendor/y/pubspec.yaml":       "name: y\n",
		"target/z/pubspec.yaml":       "name: z\n",
	}}, nil)
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}
