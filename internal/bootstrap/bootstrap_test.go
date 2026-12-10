package bootstrap

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
}
