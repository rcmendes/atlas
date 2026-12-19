package config_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/config"
	"github.com/rcmendes/atlas/internal/testutil"
)

func load(t *testing.T, yaml string) (config.Workspace, error) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "workspace.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	return config.Load(dir)
}

func TestACoreRepositoryFlaggedKnowledgeIsAKnowledgeRepository(t *testing.T) {
	w, err := load(t, testutil.ProfileYAML("git@github.com:acme/orders.git", "git@github.com:acme/hub.git")+"        knowledge: true\n")
	if err != nil || len(w.Knowledge) != 1 || w.Knowledge[0] != "acme/hub" {
		t.Fatal(w.Knowledge, err)
	}
}

func TestRepositoriesSharingAFolderNameAreRejected(t *testing.T) {
	_, err := load(t, testutil.ProfileYAML("git@github.com:a/x.git", "git@github.com:b/x.git"))
	if err == nil || !strings.Contains(err.Error(), "a/x") || !strings.Contains(err.Error(), "b/x") || !strings.Contains(err.Error(), "same folder") {
		t.Fatal(err)
	}
}

func TestExcludePathsAreValidated(t *testing.T) {
	w, err := load(t, orders+"exclude:\n  - spikes\n  - docs/legacy/\n  - labs/*\n")
	if err != nil || len(w.Exclude) != 3 || w.Exclude[0] != "spikes" || w.Exclude[1] != "docs/legacy" || w.Exclude[2] != "labs/*" {
		t.Fatal(w.Exclude, err)
	}
	for _, bad := range []string{"/abs", "a/../b", "", "  "} {
		_, err = load(t, orders+"exclude:\n  - \""+bad+"\"\n")
		if bad != "" && bad != "  " {
			// "" and whitespace normalize to empty and are rejected too
		}
		if err == nil {
			t.Fatalf("%q should fail", bad)
		}
	}
}

func TestMissingWorkspaceYamlExplainsTheFix(t *testing.T) {
	dir := t.TempDir()
	_, err := config.Load(dir)
	if err == nil {
		t.Fatal("expected an error for a missing workspace.yaml")
	}
	msg := err.Error()
	for _, want := range []string{
		"workspace.yaml",
		dir,
		"atlas setup <folder of clones>",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("error %q missing %q", msg, want)
		}
	}
	// It used to suggest `atlas init --root <this folder>`, which is not a folder of clones,
	// and to cite a README section that does not exist.
	if strings.Contains(msg, "--root "+dir) || strings.Contains(msg, "README") {
		t.Fatalf("error %q gives a wrong next step", msg)
	}
}

func TestMissingWorkspaceDirSaysTheDirDoesNotExist(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "does-not-exist")
	_, err := config.Load(dir)
	if err == nil {
		t.Fatal("expected an error for a missing workspace dir")
	}
	msg := err.Error()
	if strings.Contains(msg, "workspace.yaml not found") {
		t.Fatalf("must not blame workspace.yaml when the folder does not exist: %q", msg)
	}
	if !strings.Contains(msg, dir) || !strings.Contains(msg, "does not exist") || !strings.Contains(msg, "-C folder") {
		t.Fatalf("unexpected error: %q", msg)
	}
}

func TestEnrichmentBlockIsOptionalAndOverridesOnlyWhatItSets(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "workspace.yaml"), []byte(orders+body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	if w, err := config.Load(dir); err != nil || w.Enrichment.Configured() {
		t.Fatalf("no block: want unconfigured Enrichment, got %+v %v", w.Enrichment, err)
	}
	write("enrichment:\n  model: claude-opus-5-5\n")
	w, err := config.Load(dir)
	if err != nil {
		t.Fatalf("a model-only block must be valid: %v", err)
	}
	if e := w.Enrichment.Effective(); e.Provider != "anthropic" || e.Model != "claude-opus-5-5" || e.APIKeyEnv != "ANTHROPIC_API_KEY" {
		t.Errorf("Effective() = %+v", e)
	}
	write("enrichment:\n  provider: openai\n")
	if _, err := config.Load(dir); err == nil || !strings.Contains(err.Error(), "enrichment.provider") {
		t.Errorf("an unsupported provider must still be refused, got %v", err)
	}
}

func TestRequirementsURLTemplateIsValidated(t *testing.T) {
	base := orders + "requirements:\n  url: "
	w, err := load(t, base+"https://tracker.example/browse/{id}\n")
	if err != nil || w.RequirementURL != "https://tracker.example/browse/{id}" {
		t.Fatal(w.RequirementURL, err)
	}
	if w, err = load(t, orders); err != nil || w.RequirementURL != "" {
		t.Fatal(w.RequirementURL, err)
	}
	for _, bad := range []string{"ftp://tracker.example/{id}", "javascript:alert({id})", "//tracker.example/{id}", "https://tracker.example/browse", "https://tracker.example/{id}/{id}"} {
		_, err = load(t, base+"\""+bad+"\"\n")
		if err == nil || !strings.Contains(err.Error(), "requirements.url") {
			t.Fatalf("%q: %v", bad, err)
		}
	}
}

// orders is a profiles block listing one Core Repository, for tests about the other workspace.yaml settings.
var orders = testutil.ProfileYAML("git@github.com:acme/orders.git")

var convBase = orders + "conventions:\n"

func TestConventionRuleKindDefaultsToPinnedContract(t *testing.T) {
	w, err := load(t, convBase+"  - name: pin\n    file: x.json\n    fields: {provider: p, tag: t, asset: a}\n")
	if err != nil || len(w.Conventions) != 1 || w.Conventions[0].Kind != "pinned-contract" {
		t.Fatal(w.Conventions, err)
	}
	w, err = load(t, convBase+"  - name: pin\n    kind: pinned-contract\n    file: x.json\n    fields: {provider: p, tag: t, asset: a}\n")
	if err != nil || len(w.Conventions) != 1 || w.Conventions[0].Kind != "pinned-contract" {
		t.Fatal(w.Conventions, err)
	}
}

func TestConventionRuleWithUnknownKindIsRejectedNamingTheRule(t *testing.T) {
	_, err := load(t, convBase+"  - name: mystery\n    kind: nope\n    file: x.json\n    fields: {provider: p, tag: t, asset: a}\n")
	if err == nil || !strings.Contains(err.Error(), "conventions[0]") || !strings.Contains(err.Error(), `"mystery"`) || !strings.Contains(err.Error(), `"nope"`) {
		t.Fatal(err)
	}
}

func TestConventionPatternEscapingTheRepositoryIsRejectedNamingIt(t *testing.T) {
	for _, p := range []string{"../x.json", "a/../../x.json", "/etc/x.json"} {
		_, err := load(t, convBase+"  - name: pin\n    file: \""+p+"\"\n    fields: {provider: p, tag: t, asset: a}\n")
		if err == nil || !strings.Contains(err.Error(), "conventions[0]") || !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), "escapes the Repository") {
			t.Fatal(p, err)
		}
	}
}

func TestTopicACLConventionRuleLoadsWithItsReadAndWriteKeys(t *testing.T) {
	w, err := load(t, convBase+"  - name: acls\n    kind: topic-acl\n    file: acls/{unit}.yaml\n    fields: {read: reads, write: writes}\n")
	if err != nil || len(w.Conventions) != 1 {
		t.Fatal(w.Conventions, err)
	}
	if r := w.Conventions[0]; r.Kind != "topic-acl" || r.File != "acls/{unit}.yaml" || r.Read != "reads" || r.Write != "writes" {
		t.Fatalf("%+v", r)
	}
	_, err = load(t, convBase+"  - name: acls\n    kind: topic-acl\n    file: acls/orders.yaml\n    fields: {read: reads}\n")
	if err == nil || !strings.Contains(err.Error(), "conventions[0]") || !strings.Contains(err.Error(), `"acls"`) {
		t.Fatal(err)
	}
}

func TestGraphQLPluginConventionRuleLoadsWithItsElementPath(t *testing.T) {
	w, err := load(t, convBase+"  - name: schema-plugin\n    kind: graphql-plugin\n    file: pom.xml\n    fields: {element: plugin/configuration/schemaProvider}\n")
	if err != nil || len(w.Conventions) != 1 {
		t.Fatal(w.Conventions, err)
	}
	if r := w.Conventions[0]; r.Kind != "graphql-plugin" || r.File != "pom.xml" || r.Element != "plugin/configuration/schemaProvider" {
		t.Fatalf("%+v", r)
	}
}

func TestGraphQLPluginConventionRuleEscapingTheRepositoryIsAConfigurationError(t *testing.T) {
	for _, f := range []string{"file: ../pom.xml\n    fields: {element: plugin/p}", "file: pom.xml\n    fields: {element: ../plugin/p}"} {
		_, err := load(t, convBase+"  - name: schema-plugin\n    kind: graphql-plugin\n    "+f+"\n")
		if err == nil || !strings.Contains(err.Error(), "conventions[0]") || !strings.Contains(err.Error(), `"schema-plugin"`) || !strings.Contains(err.Error(), "escapes the Repository") {
			t.Fatal(f, err)
		}
	}
}

func profileWith(url string) string {
	return "profiles:\n  - name: main\n    core:\n      - url: \"" + url + "\"\n"
}

func TestRemoteURLStartingWithADashIsRefused(t *testing.T) {
	_, err := load(t, profileWith("--upload-pack=touch /tmp/pwned/x"))
	if err == nil || !strings.Contains(err.Error(), "profiles[0].core[0]") || !strings.Contains(err.Error(), "starts with -") {
		t.Fatalf("Load(dash URL) error = %v, want a refusal naming profiles[0].core[0]", err)
	}
}

func TestRemoteURLCarryingCredentialsIsRefusedWithoutEchoingThem(t *testing.T) {
	for _, u := range []string{
		"https://alice:hunter2pass@github.com/acme/orders.git",
		"https://ghp_abcdefghijklmnopqrstuvwxyz0123456789@github.com/acme/orders.git",
		"alice:hunter2pass@github.com:acme/orders.git",
		"https://glpat-hunter2pass0123456789@gitlab.com/acme/orders.git",
		"https://0123456789abcdef0123456789abcdef01234567@github.com/acme/orders.git",
		"http://hunter2pass@git.internal/acme/orders.git",
		"HTTPS://hunter2pass@github.com/acme/orders.git",
	} {
		_, err := load(t, profileWith(u))
		if err == nil || !strings.Contains(err.Error(), "profiles[0].core[0]") || !strings.Contains(err.Error(), "credentials") {
			t.Fatalf("Load(%q) error = %v, want a credentials refusal naming profiles[0].core[0]", u, err)
		}
		if strings.Contains(err.Error(), "hunter2pass") || strings.Contains(err.Error(), "ghp_") || strings.Contains(err.Error(), "0123456789abcdef") {
			t.Fatalf("Load(%q) error %q echoes the secret", u, err)
		}
	}
}

func TestRemoteURLWithAPlainSSHUserIsAccepted(t *testing.T) {
	for _, u := range []string{"git@github.com:acme/orders.git", "ssh://git@github.com:2222/acme/orders.git", "https://github.com/acme/orders", "git@github.com:acme/sk-payments-reconciliation-svc.git"} {
		if _, err := load(t, profileWith(u)); err != nil {
			t.Fatalf("Load(%q) error = %v, want none", u, err)
		}
	}
}

func TestDuplicateProfileNamesAreRefusedNamingTheProfile(t *testing.T) {
	_, err := load(t, "profiles:\n  - name: payments\n    core:\n      - url: git@github.com:acme/orders.git\n  - name: payments\n    core:\n      - url: git@github.com:acme/hub.git\n")
	if err == nil || !strings.Contains(err.Error(), "profiles[1]") || !strings.Contains(err.Error(), `"payments"`) {
		t.Fatalf("Load(two profiles named payments) error = %v, want a refusal naming profiles[1] and \"payments\"", err)
	}
}

func TestZeroProfilesIsRefused(t *testing.T) {
	for _, y := range []string{"profiles: []\n", "exclude:\n  - spikes\n"} {
		_, err := load(t, y)
		if err == nil || !strings.Contains(err.Error(), "profiles") || !strings.Contains(err.Error(), "at least one Workspace profile") {
			t.Fatalf("Load(%q) error = %v, want a refusal asking for at least one Workspace profile", y, err)
		}
	}
}

// inRepositoryMap makes a git Repository with the given origin and writes yaml to its .atlas/workspace.yaml.
func inRepositoryMap(t *testing.T, origin, yaml string) string {
	t.Helper()
	top := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", origin}} {
		if out, err := exec.Command("git", append([]string{"-C", top}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	ws := filepath.Join(top, ".atlas")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "workspace.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	return ws
}

// The loader reads workspace.yaml only; whether an In-Repository Map's host is a Core Repository is checked by
// the caller that resolves the scan root.
func TestLoadDoesNotCheckTheInRepositoryMapHost(t *testing.T) {
	ws := inRepositoryMap(t, "git@github.com:acme/platform.git", profileWith("git@github.com:acme/orders.git"))
	if _, err := config.Load(ws); err != nil {
		t.Fatalf("Load(%s) error = %v, want none", ws, err)
	}
}

func TestRemoteURLWithAQueryOrFragmentIsRefusedWithoutEchoingIt(t *testing.T) {
	for _, u := range []string{
		"https://gitlab.com/acme/orders.git?private_token=hunter2pass",
		"https://gitlab.com/acme/orders.git#hunter2pass",
		"git@gitlab.com:acme/orders.git?access_token=hunter2pass",
	} {
		_, err := load(t, profileWith(u))
		if err == nil || !strings.Contains(err.Error(), "profiles[0].core[0]") || !strings.Contains(err.Error(), "query string or fragment") {
			t.Fatalf("Load(%q) error = %v, want a query refusal naming profiles[0].core[0]", u, err)
		}
		if strings.Contains(err.Error(), "hunter2pass") {
			t.Fatalf("Load(%q) error %q echoes the secret", u, err)
		}
	}
}
