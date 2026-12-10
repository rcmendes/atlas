package entrypoints_test

import (
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/entrypoints"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/testutil"
)

func names(t *testing.T, tree map[string]string, units ...domain.UnitFact) []string {
	t.Helper()
	var x ports.Extractor = entrypoints.Extractor{}
	got, err := x.Extract(testutil.FileTree{Repo: "acme/r", Rev: "abc", Tree: tree}, units)
	if err != nil {
		t.Fatal(err)
	}
	if x.Stage() != ports.Surface {
		t.Fatal("stage")
	}
	var out []string
	for _, f := range got {
		if f.Provenance != domain.Extracted {
			t.Fatalf("%+v", f)
		}
		for _, e := range f.EntryPoints {
			out = append(out, string(f.UnitKey)+" "+string(e.Kind)+" "+e.Name+" @"+e.Source.Location)
		}
	}
	return out
}

func unit(path, name string) domain.UnitFact {
	k := "acme/r"
	if path != "" {
		k += "/" + path
	}
	return domain.UnitFact{UnitKey: domain.UnitKey(k), Path: path, DisplayName: name, Source: domain.Source{Repository: "acme/r"}}
}

func TestManifestsAndDockerfileYieldEntryPoints(t *testing.T) {
	got := names(t, map[string]string{
		"Cargo.toml":           "[package]\nname = \"api\"\n[[bin]]\nname = \"worker\"\npath = \"src/w.rs\"\n",
		"src/main.rs":          "fn main(){}",
		"src/bin/migrate.rs":   "fn main(){}",
		"cli/go.mod":           "module x",
		"cli/cmd/tool/main.go": "package main",
		"web/package.json":     `{"name":"web","main":"dist/index.js","bin":{"webctl":"bin/c.js"},"scripts":{"start":"node .","test":"jest"}}`,
		"Dockerfile":           "FROM x\nENTRYPOINT [\"/app/api\", \"--token=secret\"]\nCMD [\"serve\"]\n",
		"app/pubspec.yaml":     "name: app",
		"app/lib/main.dart":    "void main(){}",
		"app/bin/gen.dart":     "void main(){}",
	}, unit("", "api"), unit("cli", "x"), unit("web", "web"), unit("app", "app"))
	want := []string{
		"acme/r command /app/api @Dockerfile",
		"acme/r command api @Cargo.toml",
		"acme/r command migrate @src/bin/migrate.rs",
		"acme/r command worker @Cargo.toml",
		"acme/r/app command gen @app/bin/gen.dart",
		"acme/r/app command main @app/lib/main.dart",
		"acme/r/cli command tool @cli/cmd/tool/main.go",
		"acme/r/web exported-api dist/index.js @web/package.json",
		"acme/r/web command npm start @web/package.json",
		"acme/r/web command webctl @web/package.json",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}
