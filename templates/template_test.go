package templates_test

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestWorkflowTemplate(t *testing.T) {
	raw, err := os.ReadFile("atlas-map.yml")
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		On          map[string]any `yaml:"on"`
		Permissions map[string]string
	}
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatal(err)
	}
	if _, ok := wf.On["schedule"]; !ok {
		t.Error("no nightly schedule")
	}
	if _, ok := wf.On["workflow_dispatch"]; !ok {
		t.Error("no manual dispatch")
	}
	if wf.Permissions["contents"] != "write" {
		t.Error("cannot commit the Map")
	}
	s := string(raw)
	for _, want := range []string{`if [ -n "$ANTHROPIC_API_KEY" ]`, "enrich run", "git push", "scan --root", "repos --workspace", "ATLAS_VERSION", "install.sh", "MAP_HOME", "[skip ci]", `git add -A -- "$MAP_HOME"`, `scan --workspace "$home"`, `ATLAS_VERSION="$ATLAS_VERSION"`, "fetch-depth: 0", "github.event.repository.default_branch", "remote get-url origin", `[ -f "$home/workspace.yaml" ]`} {
		if !strings.Contains(s, want) {
			t.Errorf("template missing %q", want)
		}
	}
}
