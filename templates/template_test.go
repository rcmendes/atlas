package templates_test

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestWorkflowTemplateEnrichmentFailureStillPublishes checks that a non-zero Enrichment exit does not stop the
// Map push and still ends the job as a failure.
func TestWorkflowTemplateEnrichmentFailureStillPublishes(t *testing.T) {
	raw, err := os.ReadFile("atlas-map.yml")
	if err != nil {
		t.Fatal(err)
	}
	type step struct {
		Name            string `yaml:"name"`
		ID              string `yaml:"id"`
		If              string `yaml:"if"`
		Run             string `yaml:"run"`
		ContinueOnError bool   `yaml:"continue-on-error"`
	}
	var wf struct {
		Jobs map[string]struct {
			Steps []step `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatal(err)
	}
	steps := wf.Jobs["scan"].Steps
	enrich, publish, verdict := -1, -1, -1
	for i, s := range steps {
		switch {
		case strings.Contains(s.Run, `atlas -C "$home" enrich`):
			enrich = i
		case strings.Contains(s.Run, "git push"):
			publish = i
		case strings.Contains(s.If, ".outcome"):
			verdict = i
		}
	}
	if enrich < 0 || publish < 0 || verdict < 0 {
		t.Fatalf("steps: enrich=%d publish=%d verdict=%d, want all found", enrich, publish, verdict)
	}
	if strings.Contains(steps[enrich].Run, "git push") || strings.Contains(steps[enrich].Run, `scan --root`) {
		t.Error("Enrichment must be a step of its own, apart from the scan and the push")
	}
	if !(enrich < publish && publish < verdict) {
		t.Errorf("step order enrich=%d publish=%d verdict=%d, want enrich < publish < verdict", enrich, publish, verdict)
	}
	if !steps[enrich].ContinueOnError || steps[enrich].ID == "" {
		t.Errorf("Enrichment step continue-on-error=%v id=%q, want true and a non-empty id", steps[enrich].ContinueOnError, steps[enrich].ID)
	}
	if want := "steps." + steps[enrich].ID + ".outcome == 'failure'"; !strings.Contains(steps[verdict].If, want) {
		t.Errorf("final step if = %q, want it to contain %q", steps[verdict].If, want)
	}
	if !strings.Contains(steps[verdict].Run, "exit 1") {
		t.Errorf("final step run = %q, want it to exit 1", steps[verdict].Run)
	}
}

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
	for _, want := range []string{`if [ -n "$ANTHROPIC_API_KEY" ]`, `atlas -C "$home" enrich`, "git push", `-C "$home" scan --root "$root"`, `-C "$home" clone --root "$root"`, "ATLAS_VERSION", "install.sh", "MAP_HOME", "[skip ci]", `git add -A -- "$MAP_HOME"`, `ATLAS_VERSION="$ATLAS_VERSION"`, "fetch-depth: 0", "github.event.repository.default_branch"} {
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
	// CI and laptops share one cloning path (ADR-0019): atlas clone, called once, and no shell clone loop.
	if n := strings.Count(s, `atlas -C "$home" clone`); n != 1 {
		t.Errorf("template calls atlas clone %d times, want 1", n)
	}
	for _, loop := range []string{"git clone", "while IFS= read", `-C "$home" repos`} {
		if strings.Contains(s, loop) {
			t.Errorf("template still has the shell clone loop's %q", loop)
		}
	}
	// The read-only clone token must never reach global git config, where its insteadOf rewrite
	// would also apply to the Map push: it lives only in the environment of the atlas clone call.
	if strings.Contains(s, "git config --global") || strings.Count(s, "GIT_CONFIG_COUNT=2") != 1 ||
		!strings.Contains(s, `GIT_CONFIG_COUNT=2 GIT_CONFIG_KEY_0="url.$auth.insteadOf"`) {
		t.Error("the clone token must be scoped to the atlas clone call")
	}
	// The job commits only an In-Repository Map's folder; a dedicated Map only pushes.
	publish := s[strings.Index(s, "name: Publish the Map"):]
	if g, add := strings.Index(publish, `if [ "$MAP_HOME" != "." ]`), strings.Index(publish, "git commit"); g < 0 || add < g || strings.Index(publish, "fi\n") < add {
		t.Error("only an In-Repository Map should be committed by the job")
	}
}
