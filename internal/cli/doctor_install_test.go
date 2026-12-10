package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apoema/atlas/internal/adapters/harness"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/maprepo"
)

// healthy builds a machine where every doctor check passes: a Workspace with a scanned local
// Map, the skill installed into Claude Code, and every external command succeeding. Tests break
// one thing at a time. runs records the external commands doctor ran.
func healthy(t *testing.T, workspaceYAML string) (home string, runs *[]string) {
	t.Helper()
	home = t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	ws := domain.DefaultWorkspaceDir(home, "acme")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if workspaceYAML == "" {
		workspaceYAML = "repositories:\n  - git@github.com:acme/orders.git\n"
	}
	for f, body := range map[string]string{"workspace.yaml": workspaceYAML, "map.json": "{}"} {
		if err := os.WriteFile(filepath.Join(ws, f), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := maprepo.EnsureRepo(ws); err != nil {
		t.Fatal(err)
	}
	if _, _, err := harness.Install(home, harness.MapConfig{Workspace: "acme", WorkspaceDir: ws}, nil); err != nil {
		t.Fatal(err)
	}

	oldEnv, oldRun := doctorEnv, runCmd
	t.Cleanup(func() { doctorEnv, runCmd = oldEnv, oldRun })
	doctorEnv = func() pathEnv {
		return pathEnv{exeDir: "/usr/local/bin", loginPATH: "/usr/local/bin:/usr/bin", shell: "/bin/zsh", home: home}
	}
	runs = new([]string)
	runCmd = func(name string, args ...string) error {
		*runs = append(*runs, name+" "+strings.Join(args, " "))
		return nil
	}
	return home, runs
}

func runDoctor(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out strings.Builder
	err := doctor(args, &out)
	return out.String(), err
}

func TestDoctorPassesOnAHealthyInstallAndSaysWhatItChecked(t *testing.T) {
	healthy(t, "")
	out, err := runDoctor(t)
	if err != nil {
		t.Fatalf("want exit 0, got %v\n%s", err, out)
	}
	for _, want := range []string{"atlas ", "git", "gh", "Claude Code", "acme", "last scan", "local-only"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "FAIL") || strings.Contains(out, "warn") {
		t.Errorf("healthy install reported a problem:\n%s", out)
	}
}

func TestDoctorFailsWithAFixWhenNoWorkspaceExists(t *testing.T) {
	home, _ := healthy(t, "")
	if err := os.RemoveAll(filepath.Join(home, ".atlas")); err != nil {
		t.Fatal(err)
	}
	out, err := runDoctor(t)
	if err == nil || !strings.Contains(out, "atlas setup") {
		t.Errorf("want failure that points at atlas setup, got %v\n%s", err, out)
	}
}

func TestDoctorFailsWhenTheSkillIsNotInstalledOrKeepsAPlaceholder(t *testing.T) {
	home, _ := healthy(t, "")
	skill := filepath.Join(home, ".claude/skills/atlas/SKILL.md")
	body, _ := os.ReadFile(skill)
	if err := os.WriteFile(skill, append(body, []byte("\n- Map: CHANGE-ME\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runDoctor(t)
	if err == nil || !strings.Contains(out, "placeholder") {
		t.Errorf("want a placeholder failure, got %v\n%s", err, out)
	}

	if err := os.Remove(filepath.Join(home, ".claude/commands/atlas-enrich.md")); err != nil {
		t.Fatal(err)
	}
	out, err = runDoctor(t)
	if err == nil || !strings.Contains(out, "atlas install") || !strings.Contains(out, "atlas-enrich.md") {
		t.Errorf("want a missing-command failure that names the file and atlas install, got %v\n%s", err, out)
	}
}

func TestDoctorWarnsButPassesWhenGhIsNotSignedIn(t *testing.T) {
	healthy(t, "")
	runCmd = func(name string, args ...string) error {
		if name == "gh" {
			return errors.New("not logged in")
		}
		return nil
	}
	out, err := runDoctor(t)
	if err != nil {
		t.Fatalf("gh is only needed for pull request history; want exit 0, got %v", err)
	}
	if !strings.Contains(out, "warn") || !strings.Contains(out, "gh auth login") {
		t.Errorf("want a warn line with the fix:\n%s", out)
	}
}

func TestDoctorFailsWhenGitIsMissing(t *testing.T) {
	healthy(t, "")
	runCmd = func(name string, args ...string) error {
		if name == "git" {
			return exec.ErrNotFound
		}
		return nil
	}
	if out, err := runDoctor(t); err == nil || !strings.Contains(out, "git") {
		t.Errorf("want git failure, got %v\n%s", err, out)
	}
}

func TestDoctorFailsWhenEnrichmentIsConfiguredWithoutItsKey(t *testing.T) {
	healthy(t, "repositories:\n  - git@github.com:acme/orders.git\nenrichment:\n  provider: anthropic\n  model: m\n  api_key_env: ATLAS_DOCTOR_TEST_KEY\n")
	t.Setenv("ATLAS_DOCTOR_TEST_KEY", "")
	out, err := runDoctor(t)
	if err == nil || !strings.Contains(out, "ATLAS_DOCTOR_TEST_KEY") {
		t.Errorf("want the missing key named, got %v\n%s", err, out)
	}
	t.Setenv("ATLAS_DOCTOR_TEST_KEY", "k")
	if out, err := runDoctor(t); err != nil {
		t.Errorf("key set, want pass: %v\n%s", err, out)
	}
}

func TestDoctorFailsOnAnInvalidWorkspaceYAMLAndAnUnscannedMap(t *testing.T) {
	home, _ := healthy(t, "repositories: []\n")
	if out, err := runDoctor(t); err == nil || !strings.Contains(out, "workspace.yaml") {
		t.Errorf("want invalid workspace.yaml failure, got %v\n%s", err, out)
	}

	ws := domain.DefaultWorkspaceDir(home, "acme")
	if err := os.WriteFile(filepath.Join(ws, "workspace.yaml"), []byte("repositories:\n  - git@github.com:acme/orders.git\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(ws, "map.json")); err != nil {
		t.Fatal(err)
	}
	if out, err := runDoctor(t); err == nil || !strings.Contains(out, "atlas scan") {
		t.Errorf("want a not-scanned failure pointing at atlas scan, got %v\n%s", err, out)
	}
}

func TestDoctorChecksThatTheMapRemoteResolves(t *testing.T) {
	home, runs := healthy(t, "")
	ws := domain.DefaultWorkspaceDir(home, "acme")
	if out, err := exec.Command("git", "-C", ws, "remote", "add", "origin", "git@github.com:acme/teamigo-hub.git").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	runCmd = func(name string, args ...string) error {
		*runs = append(*runs, name+" "+strings.Join(args, " "))
		if name == "git" && len(args) > 0 && args[0] == "ls-remote" {
			return errors.New("repository not found")
		}
		return nil
	}
	out, err := runDoctor(t)
	if err == nil || !strings.Contains(out, "teamigo-hub") || !strings.Contains(out, "does not resolve") {
		t.Errorf("want the unresolvable URL named, got %v\n%s", err, out)
	}
}

func TestDoctorWorkspaceFlagChecksThatFolderOnly(t *testing.T) {
	home, _ := healthy(t, "")
	other := filepath.Join(t.TempDir(), "ws")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := runDoctor(t, "--workspace", other)
	if err == nil || !strings.Contains(out, other) || strings.Contains(out, filepath.Join(home, ".atlas")) {
		t.Errorf("want only %s reported as failing, got %v\n%s", other, err, out)
	}
}

func TestDoctorFailsWhenTheSkillMapURLIsNotTheMapsOrigin(t *testing.T) {
	home, _ := healthy(t, "")
	ws := domain.DefaultWorkspaceDir(home, "acme")
	if out, err := exec.Command("git", "-C", ws, "remote", "add", "origin", "git@github.com:acme/teamigo.git").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	// The mistyped URL from the ticket: installed into the skill without any check.
	if _, _, err := harness.Install(home, harness.MapConfig{MapURL: "git@github.com:acme/teamigo-hub.git", Workspace: "acme", WorkspaceDir: ws}, nil); err != nil {
		t.Fatal(err)
	}
	out, err := runDoctor(t)
	if err == nil || !strings.Contains(out, "teamigo-hub") || !strings.Contains(out, "atlas install --map git@github.com:acme/teamigo.git") {
		t.Errorf("want the mismatch and the corrected install command, got %v\n%s", err, out)
	}
	if _, _, err := harness.Install(home, harness.MapConfig{MapURL: "git@github.com:acme/teamigo.git", Workspace: "acme", WorkspaceDir: ws}, nil); err != nil {
		t.Fatal(err)
	}
	if out, err := runDoctor(t); err != nil {
		t.Errorf("matching URL, want pass: %v\n%s", err, out)
	}
}
