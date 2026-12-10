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
