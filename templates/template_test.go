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
	for _, want := range []string{`if [ -n "$ANTHROPIC_API_KEY" ]`, `atlas -C "$home" enrich`, "git push", `-C "$home" scan --root "$root"`, `-C "$home" repos`, "ATLAS_VERSION", "install.sh", "MAP_HOME", "[skip ci]", `git add -A -- "$MAP_HOME"`, `ATLAS_VERSION="$ATLAS_VERSION"`, "fetch-depth: 0", "github.event.repository.default_branch", "remote get-url origin"} {
		if !strings.Contains(s, want) {
			t.Errorf("template missing %q", want)
		}
	}
	// One Workspace per Map repository (ADR-0010): no loop over child folders, no removed flags.
	for _, gone := range []string{`"$home"/*/workspace.yaml`, "--workspace", "--commit"} {
		if strings.Contains(s, gone) {
			t.Errorf("template still has %q", gone)
		}
	}
	// scan and enrich commit in a dedicated Map repository, so the identity is set before them.
	if id, sc := strings.Index(s, `git config user.email`), strings.Index(s, `-C "$home" scan`); id < 0 || id > sc {
		t.Error("the git identity must be set before scanning")
	}
	// The read-only clone token must never reach global git config, where its insteadOf rewrite
	// would also apply to the Map push.
	if strings.Contains(s, "git config --global") || strings.Count(s, "git clone") != 1 || strings.Count(s, `clone "$url"`) != 2 {
		t.Error("the clone token must be scoped to the clones through the clone function")
	}
	// The job commits only an In-Repository Map's folder; a dedicated Map only pushes.
	publish := s[strings.Index(s, "name: Publish the Map"):]
	if g, add := strings.Index(publish, `if [ "$MAP_HOME" != "." ]`), strings.Index(publish, "git commit"); g < 0 || add < g || strings.Index(publish, "fi\n") < add {
		t.Error("only an In-Repository Map should be committed by the job")
	}
}
