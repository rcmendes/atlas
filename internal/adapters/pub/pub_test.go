package pub_test

import (
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/cargo"
	"github.com/rcmendes/atlas/internal/adapters/pub"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/testutil"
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

func nativeHookFacts(t *testing.T, pubspec, hook string) []domain.UnitFact {
	t.Helper()
	v := testutil.FileTree{Repo: "acme/mobile", Rev: "abc", Tree: map[string]string{
		"pubspec.yaml":    pubspec,
		"hook/build.dart": hook,
		"rust/Cargo.toml": "[package]\nname = \"shop-notes\"\n",
		"rust/src/lib.rs": "",
		"lib/main.dart":   "",
	}}
	prior := []domain.UnitFact{
		{UnitKey: "acme/mobile", Path: "", DisplayName: "shop_app", Kind: domain.App, Provenance: domain.Extracted, Source: domain.Source{Repository: "acme/mobile", Extractor: "pub"}},
		{UnitKey: "acme/mobile/rust", Path: "rust", DisplayName: "shop-notes", Kind: domain.Library, Provenance: domain.Extracted, Source: domain.Source{Repository: "acme/mobile", Extractor: "cargo"}},
	}
	got, err := pub.NativeAssetsExtractor{}.Extract(v, prior)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestNativeRustBuildHookRequiresTheRustToolchainAndAnInsideReference(t *testing.T) {
	hook := "output.dependencies.add(input.packageRoot.resolve('rust/Cargo.toml'));"
	for _, tc := range []struct {
		name    string
		pubspec string
		hook    string
	}{
		{"no rust toolchain", "name: shop_app\ndependencies:\n  flutter:\n    sdk: flutter\n", hook},
		{"missing reference", "name: shop_app\ndependencies:\n  native_toolchain_rust: ^1.0.7\n", "await RustBuilder(assetName: 'notes_core').run();"},
		{"reference escapes the repository", "name: shop_app\ndependencies:\n  native_toolchain_rust: ^1.0.7\n", "output.dependencies.add(input.packageRoot.resolve('../rust/Cargo.toml'));"},
		{"commented reference", "name: shop_app\ndependencies:\n  native_toolchain_rust: ^1.0.7\n", "// " + hook},
	} {
		if got := nativeHookFacts(t, tc.pubspec, tc.hook); len(got) != 0 {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
}

func TestNativeRustBuildHookAcceptsDevDependencyOnTheRustToolchain(t *testing.T) {
	got := nativeHookFacts(t, "name: shop_app\ndev_dependencies:\n  native_toolchain_rust: ^1.0.7\n", "output.dependencies.add(input.packageRoot.resolve('rust/Cargo.toml'));")
	if len(got) != 1 || len(got[0].Bundles) != 1 || got[0].Bundles[0].To != "acme/mobile/rust" {
		t.Fatalf("%+v", got)
	}
}

func TestNativeRustBuildHookBundlesCargoLibrary(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/mobile", Rev: "abc", Tree: map[string]string{
		"pubspec.yaml":  "name: shop_app\ndependencies:\n  flutter:\n    sdk: flutter\n  native_toolchain_rust: ^1.0.7\n",
		"lib/main.dart": "",
		"hook/build.dart": `import 'package:native_toolchain_rust/native_toolchain_rust.dart';

void main(List<String> args) async {
  output.dependencies.add(input.packageRoot.resolve('rust/Cargo.toml'));
  await RustBuilder(assetName: 'notes_core').run(input: input, output: output);
}
`,
		"rust/Cargo.toml": "[package]\nname = \"shop-notes\"\n",
		"rust/src/lib.rs": "",
	}}
	var prior []domain.UnitFact
	cargoFacts, err := cargo.Extractor{}.Extract(v, nil)
	if err != nil {
		t.Fatal(err)
	}
	prior = append(prior, cargoFacts...)
	pubFacts, err := pub.Extractor{}.Extract(v, prior)
	if err != nil {
		t.Fatal(err)
	}
	prior = append(prior, pubFacts...)
	got, err := pub.NativeAssetsExtractor{}.Extract(v, prior)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].UnitKey != "acme/mobile" || len(got[0].Bundles) != 1 || got[0].Bundles[0].To != "acme/mobile/rust" {
		t.Fatalf("%+v", got)
	}
	wantSource := domain.Source{Repository: "acme/mobile", SHA: "abc", Extractor: "pub-native-assets", Location: "hook/build.dart"}
	if got[0].Source != wantSource || got[0].Bundles[0].Source != wantSource || got[0].Provenance != domain.Extracted {
		t.Fatalf("%+v", got[0])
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
	got, err := pub.Extractor{}.Extract(ports.Filtered(testutil.FileTree{Repo: "acme/mobile", Rev: "abc", Tree: map[string]string{
		"node_modules/x/pubspec.yaml": "name: x\n",
		"vendor/y/pubspec.yaml":       "name: y\n",
		"target/z/pubspec.yaml":       "name: z\n",
	}}, nil), nil)
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}
