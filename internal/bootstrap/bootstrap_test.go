package bootstrap

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/domain"
)

func TestKnowledgeIndicatorsIncludeAnExplicitDescriptorFlag(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".atlas.yaml"), []byte("knowledge: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := knowledgeIndicators(dir)
	if !slices.Contains(got, "descriptor knowledge flag") {
		t.Fatalf("indicators=%v", got)
	}
}

func TestKnowledgeIndicatorsIgnoreANestedDescriptor(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "components", "orders")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, ".atlas.yaml"), []byte("knowledge: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := knowledgeIndicators(dir); slices.Contains(got, "descriptor knowledge flag") {
		t.Fatalf("a nested descriptor is not the Repository's Knowledge flag: %v", got)
	}
}

func TestUnifiedDiffUsesUnifiedHeadersAndLineMarkers(t *testing.T) {
	got := UnifiedDiff("before\nsame\n", "after\nsame\n", "existing", "proposed")
	for _, want := range []string{"--- existing\n", "+++ proposed\n", "@@ -1,2 +1,2 @@\n", "-before\n", "+after\n", " same\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("diff lacks %q:\n%s", want, got)
		}
	}
}

func TestRenderLeavesOptionalBlocksAsComments(t *testing.T) {
	got := Render(Discovery{Repositories: []Repository{{Remote: "git@github.com:acme/orders.git", Name: "acme/orders"}}})
	for _, want := range []string{"# requirements:\n", "# enrichment:\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("rendered yaml lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "\nrequirements:\n") || strings.Contains(got, "\nenrichment:\n") {
		t.Fatalf("optional blocks must stay commented:\n%s", got)
	}
	if !strings.Contains(got, "#   model: claude-sonnet-5-5\n") {
		t.Errorf("the enrichment example should suggest the current Sonnet model:\n%s", got)
	}
}

func TestMergeOfTheOldFormProposesKnowledgeOnlyWhenAbsent(t *testing.T) {
	d := Discovery{
		Repositories: []Repository{{Remote: "git@github.com:acme/docs.git", Name: "acme/docs"}},
		Knowledge:    []KnowledgeCandidate{{Remote: "git@github.com:acme/docs.git"}},
	}
	bare := "repositories:\n- git@github.com:acme/docs.git" // no trailing newline, unindented items
	got, missing, err := merge([]byte(bare), d)
	if err != nil || len(missing) != 0 {
		t.Fatal(err, missing)
	}
	if !strings.HasPrefix(string(got), bare+"\n\n") || strings.Contains(string(got), "internal:") || !strings.Contains(string(got), "knowledge:\n  - git@github.com:acme/docs.git\n") {
		t.Errorf("absent keys not proposed:\n%s", got)
	}

	kept := "repositories:\n  - git@github.com:acme/docs.git\ninternal:\n  prefixes: [acme-]\nknowledge: []\n"
	if got, _, err := merge([]byte(kept), d); err != nil || string(got) != kept {
		t.Errorf("present keys must be left alone, got %v:\n%s", err, got)
	}
}

func TestMergeRefusesToRewriteAFlowList(t *testing.T) {
	d := Discovery{Repositories: []Repository{{Remote: "git@github.com:acme/new.git", Name: "acme/new"}}}
	if _, _, err := merge([]byte("repositories: [git@github.com:acme/old.git]\n"), d); err == nil || !strings.HasSuffix(err.Error(), "add git@github.com:acme/new.git by hand") {
		t.Errorf("want an error naming the remote to add, got %v", err)
	}
}

func TestMergeAddsNewClonesToTheOneWorkspaceProfileAfterItsLastEntry(t *testing.T) {
	d := Discovery{
		Repositories: []Repository{
			{Remote: "git@github.com:acme/docs.git", Name: "acme/docs"},
			{Remote: "git@github.com:acme/new.git", Name: "acme/new"},
			{Remote: "git@github.com:acme/wiki.git", Name: "acme/wiki"},
		},
		Owners:    []domain.GitOwner{"github.com/acme"},
		Knowledge: []KnowledgeCandidate{{Remote: "git@github.com:acme/wiki.git", Indicators: []string{"glossary"}}},
	}
	existing := "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/docs.git\n        knowledge: true # kept\n      - url: git@github.com:acme/gone.git\n    # prefixes: [acme-]\nexclude:\n  - vendor\n"
	got, missing, err := merge([]byte(existing), d)
	if err != nil {
		t.Fatal(err)
	}
	want := "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/docs.git\n        knowledge: true # kept\n      - url: git@github.com:acme/gone.git\n" +
		"      - url: git@github.com:acme/new.git\n      - url: git@github.com:acme/wiki.git\n        knowledge: true # proposed: glossary\n" +
		"    # prefixes: [acme-]\nexclude:\n  - vendor\n"
	if string(got) != want {
		t.Errorf("merge(profiles form) =\n%s\nwant\n%s", got, want)
	}
	if fmt.Sprint(missing) != "[acme/gone]" {
		t.Errorf("merge(profiles form) missing = %v, want [acme/gone]", missing)
	}

	// The last entry spanning two lines: new entries go after its last line, not its first.
	twoLine := "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/docs.git\n        knowledge: true\n"
	got, _, err = merge([]byte(twoLine), Discovery{Repositories: []Repository{{Remote: "git@github.com:acme/new.git", Name: "acme/new"}}})
	if err != nil || string(got) != twoLine+"      - url: git@github.com:acme/new.git\n" {
		t.Errorf("merge after a two-line entry = %v:\n%s", err, got)
	}
}

func TestMergeLeavesAFileWithSeveralWorkspaceProfilesToTheUser(t *testing.T) {
	d := Discovery{Repositories: []Repository{{Remote: "git@github.com:acme/new.git", Name: "acme/new"}}}
	two := "profiles:\n  - name: a\n    core:\n      - url: git@github.com:acme/one.git\n  - name: b\n    core:\n      - url: git@github.com:acme/two.git\n"
	if _, _, err := merge([]byte(two), d); err == nil || !strings.Contains(err.Error(), "add git@github.com:acme/new.git by hand") {
		t.Errorf("merge(two profiles) error = %v, want one naming the remote to add by hand", err)
	}
	listed := Discovery{Repositories: []Repository{{Remote: "git@github.com:acme/two.git", Name: "acme/two"}}}
	if got, _, err := merge([]byte(two), listed); err != nil || string(got) != two {
		t.Errorf("merge(two profiles, nothing new) = %v:\n%s", err, got)
	}
}
