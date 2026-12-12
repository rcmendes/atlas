package gomod_test

import (
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/gomod"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/testutil"
)

func view(tree map[string]string) testutil.FileTree {
	return testutil.FileTree{Repo: "acme/orders", Rev: "abc123", Tree: tree}
}

func src(loc string) domain.Source {
	return domain.Source{Repository: "acme/orders", SHA: "abc123", Extractor: "gomod", Location: loc}
}

func TestLibraryModuleYieldsUnitNamedByModulePath(t *testing.T) {
	var x ports.Extractor = gomod.Extractor{}
	got, err := x.Extract(view(map[string]string{"go.mod": "module github.com/acme/orders\n\ngo 1.22\n", "orders.go": "package orders\n"}), nil)
	want := []domain.UnitFact{{UnitKey: "acme/orders", DisplayName: "github.com/acme/orders", Kind: domain.Library, Provenance: domain.Extracted, Source: src("go.mod"),
		Provides: []domain.Interface{{Kind: domain.Package, Name: "github.com/acme/orders", Provenance: domain.Extracted, Source: src("go.mod")}}}}
	if err != nil || x.Stage() != ports.Structure || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestMainPackageMarksToolOrServiceAndIgnoresNestedModules(t *testing.T) {
	cases := map[string]struct {
		tree map[string]string
		want domain.UnitKind
	}{
		"tool":                 {map[string]string{"go.mod": "module m\n", "cmd/x/main.go": "package main\n"}, domain.Tool},
		"service":              {map[string]string{"go.mod": "module m\n", "main.go": "package main\nimport \"net/http\"\n"}, domain.Service},
		"test only":            {map[string]string{"go.mod": "module m\n", "x_test.go": "package main\n"}, domain.Library},
		"nested module's main": {map[string]string{"go.mod": "module m\n", "tools/go.mod": "module m/tools\n", "tools/main.go": "package main\n"}, domain.Library},
	}
	for name, c := range cases {
		got, err := gomod.Extractor{}.Extract(view(c.tree), nil)
		if err != nil || got[0].Kind != c.want {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
}

func TestSubfolderModuleKeyedByPath(t *testing.T) {
	got, _ := gomod.Extractor{}.Extract(view(map[string]string{"svc/api/go.mod": "module github.com/acme/api\n", "svc/api/main.go": "package main\n"}), nil)
	if len(got) != 1 || got[0].UnitKey != "acme/orders/svc/api" || got[0].Path != "svc/api" || got[0].Kind != domain.Tool {
		t.Fatalf("%+v", got)
	}
}

func TestRequiresAndReplacesBecomeDependenciesWithPins(t *testing.T) {
	got, err := gomod.Extractor{}.Extract(view(map[string]string{"go.mod": `module github.com/acme/orders

require (
	github.com/acme/billing v1.2.0
	github.com/acme/local v0.1.0
	github.com/acme/fork v1.0.0
	github.com/spf13/cobra v1.8.0
	gopkg.in/yaml.v3 v3.0.1
)

replace github.com/acme/local => ../local

replace github.com/acme/fork v1.0.0 => github.com/me/fork v1.0.1
`}), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.Dependency{
		{Name: "github.com/acme/billing", Kind: domain.GitDependency, GitURL: "https://github.com/acme/billing", Pin: "v1.2.0", Source: src("go.mod")},
		{Name: "github.com/acme/local", Kind: domain.PathDependency, Pin: "v0.1.0", Source: src("go.mod")},
		{Name: "github.com/me/fork", Kind: domain.GitDependency, GitURL: "https://github.com/me/fork", Pin: "v1.0.1", Source: src("go.mod")},
		{Name: "github.com/spf13/cobra", Kind: domain.GitDependency, GitURL: "https://github.com/spf13/cobra", Pin: "v1.8.0", Source: src("go.mod")},
		{Name: "gopkg.in/yaml.v3", Kind: domain.RegistryDependency, Pin: "v3.0.1", Source: src("go.mod")},
	}
	if !reflect.DeepEqual(got[0].Dependencies, want) {
		t.Fatalf("%+v", got[0].Dependencies)
	}
}

func TestInvalidGoModIsAnError(t *testing.T) {
	if _, err := (gomod.Extractor{}).Extract(view(map[string]string{"go.mod": "module"}), nil); err == nil {
		t.Fatal("want error")
	}
}

func TestNoGoModYieldsNothing(t *testing.T) {
	if got, err := (gomod.Extractor{}).Extract(view(map[string]string{"a.go": "package a"}), nil); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

func TestVendoredModulesAreSkipped(t *testing.T) {
	got, err := gomod.Extractor{}.Extract(ports.Filtered(view(map[string]string{
		"vendor/x/go.mod":       "module example.com/acme/x\n",
		"node_modules/y/go.mod": "module example.com/acme/y\n",
		"target/z/go.mod":       "module example.com/acme/z\n",
	}), nil), nil)
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}
