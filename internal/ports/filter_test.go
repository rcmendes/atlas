package ports_test

import (
	"testing"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/testutil"
)

func tree(files ...string) testutil.FileTree {
	t := map[string]string{}
	for _, f := range files {
		t[f] = "x"
	}
	return testutil.FileTree{Repo: "acme/r", Rev: "abc", Tree: t}
}

func TestFilteredHidesSkippedDirsAndExcludedPaths(t *testing.T) {
	v := ports.Filtered(tree(
		"package.json", "spikes/exp/package.json", "docs/examples/package.json",
		"libs/x/fixtures/package.json", "scratch/package.json", "scratch/deep/package.json",
		"glob/a/package.json", "glob/b/package.json", "keep/package.json",
	), []string{"scratch", "glob/*"})
	// spikes, examples and fixtures segments are always skipped; scratch is an exclude prefix and
	// glob/* a glob that also hides everything under glob/<anything>.
	want := []string{"keep/package.json", "package.json"}
	got := v.Files()
	if len(got) != len(want) {
		t.Fatalf("%v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%v want %v", got, want)
		}
	}
	if _, ok := v.Read("scratch/package.json"); ok {
		t.Fatal("Read should hide excluded files")
	}
	if _, ok := v.Read("package.json"); !ok {
		t.Fatal("Read should keep other files")
	}
}

func TestFilteredKeepsNameSHAAndTreeHash(t *testing.T) {
	v := ports.Filtered(tree("package.json"), nil)
	if v.Name() != domain.RepositoryName("acme/r") || v.SHA() != "abc" {
		t.Fatal(v.Name(), v.SHA())
	}
}

func TestFilteredHidesDependencyFolders(t *testing.T) {
	v := ports.Filtered(tree(
		"a/vendor/openapi.yaml", "node_modules/x/package.json", "svc/target/openapi.json", "keep/vendorish/go.mod", "go.mod",
	), nil)
	got := v.Files()
	want := []string{"go.mod", "keep/vendorish/go.mod"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("%v want %v", got, want)
	}
}

func TestSkipMatchNamesGroupAndRule(t *testing.T) {
	for _, c := range []struct {
		file, group, rule string
		exclude           []string
	}{
		{"a/vendor/x/go.mod", "a/vendor", "dependency folder", nil},
		{"node_modules/p/package.json", "node_modules", "dependency folder", nil},
		{"libs/x/fixtures/f.json", "libs/x/fixtures", "fixtures", nil},
		{"spikes/e/p.json", "spikes", "spikes", nil},
		{"docs/examples/p.json", "docs/examples", "examples", nil},
		{"legacy/a/b.go", "legacy/*", "exclude", []string{"legacy/*"}},
		{"scratch/t/p.json", "scratch", "exclude", []string{"scratch/"}},
	} {
		m, ok := ports.SkipMatch(c.file, c.exclude)
		if !ok || m.Group != c.group || m.Rule != c.rule {
			t.Errorf("%s: %+v %v want %s (%s)", c.file, m, ok, c.group, c.rule)
		}
	}
	if _, ok := ports.SkipMatch("src/main.go", nil); ok {
		t.Fatal("src/main.go must not be skipped")
	}
}
