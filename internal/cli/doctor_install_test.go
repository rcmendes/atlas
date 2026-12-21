package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/harness"
	"github.com/rcmendes/atlas/internal/config"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/maprepo"
	"github.com/rcmendes/atlas/internal/ports"
)

// healthy builds a machine whose blocking doctor checks pass: a Workspace with a scanned local
// Map, the skill installed into Claude Code, and every external command succeeding. Its dedicated
// Map layout still gets the explicit scan-root warning. Tests break one thing at a time. runs
// records the external commands doctor ran.
func healthy(t *testing.T, workspaceYAML string) (home string, runs *[]string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	ws := domain.DefaultWorkspaceDir(home, "acme")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if workspaceYAML == "" {
		workspaceYAML = profileYAML("git@github.com:acme/orders.git")
	}
	for f, body := range map[string]string{"workspace.yaml": workspaceYAML, "map.json": "{}"} {
		if err := os.WriteFile(filepath.Join(ws, f), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := maprepo.EnsureRepo(ws); err != nil {
		t.Fatal(err)
	}
	if _, err := harness.Install(home, nil); err != nil {
		t.Fatal(err)
	}
	listWorkspace(t, home, healthyEntry(home))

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
	if strings.Contains(out, "FAIL") {
		t.Errorf("healthy install reported a blocking problem:\n%s", out)
	}
	if strings.Contains(out, "warn") && !strings.Contains(out, "scan root cannot be determined") {
		t.Errorf("healthy install reported an unexpected warning:\n%s", out)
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

func TestDoctorChecksTheKeyOnlyWhenWorkspaceYamlConfiguresEnrichment(t *testing.T) {
	healthy(t, "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	if out, err := runDoctor(t); err != nil || strings.Contains(out, "Enrichment API key") {
		t.Errorf("no enrichment block is Agent mode, not a failure: %v\n%s", err, out)
	}
	healthy(t, profileYAML("git@github.com:acme/orders.git")+"enrichment:\n  model: claude-opus-5-5\n")
	t.Setenv("ANTHROPIC_API_KEY", "")
	if out, err := runDoctor(t); err == nil || !strings.Contains(out, "export ANTHROPIC_API_KEY") {
		t.Errorf("a model-only block needs the default key: %v\n%s", err, out)
	}
}

func TestDoctorFailsWhenEnrichmentIsConfiguredWithoutItsKey(t *testing.T) {
	healthy(t, profileYAML("git@github.com:acme/orders.git")+"enrichment:\n  provider: anthropic\n  model: m\n  api_key_env: ATLAS_DOCTOR_TEST_KEY\n")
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
	home, _ := healthy(t, profileYAML())
	if out, err := runDoctor(t); err == nil || !strings.Contains(out, "workspace.yaml") {
		t.Errorf("want invalid workspace.yaml failure, got %v\n%s", err, out)
	}

	ws := domain.DefaultWorkspaceDir(home, "acme")
	if err := os.WriteFile(filepath.Join(ws, "workspace.yaml"), []byte(profileYAML("git@github.com:acme/orders.git")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(ws, "map.json")); err != nil {
		t.Fatal(err)
	}
	if out, err := runDoctor(t); err == nil || !strings.Contains(out, " scan`") {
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

func initDoctorRepo(t *testing.T, root, name, remote string) string {
	t.Helper()
	repo := filepath.Join(root, name)
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, step := range [][]string{
		{"init", "-q", "-b", "main"},
		{"remote", "add", "origin", remote},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, step...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", step, err, out)
		}
	}
	return repo
}

func TestDoctorFailsWhenAListedRepositoryIsMissingUnderTheInferableScanRoot(t *testing.T) {
	home, _ := healthy(t, "")
	root := t.TempDir()
	orders := initDoctorRepo(t, root, "orders", "git@github.com:acme/orders.git")
	ws := filepath.Join(orders, ".atlas")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := profileYAML("git@github.com:acme/orders.git", "git@github.com:acme/billing.git")
	for f, body := range map[string]string{"workspace.yaml": yaml, "map.json": "{}"} {
		if err := os.WriteFile(filepath.Join(ws, f), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	out, err := runDoctorOn(t, home, ws)
	if err == nil {
		t.Fatalf("want a blocking failure for the missing clone:\n%s", out)
	}
	for _, want := range []string{"acme/billing", root, "not cloned", "Repository clones"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
}

func TestRepositoryClonesCheckToleratesFewerRemoteURLsThanRepositories(t *testing.T) {
	root := t.TempDir()
	orders := initDoctorRepo(t, root, "orders", "git@github.com:acme/orders.git")
	wsDir := filepath.Join(orders, ".atlas")
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "workspace.yaml"), []byte(profileYAML("git@github.com:acme/orders.git")), 0o644); err != nil {
		t.Fatal(err)
	}
	ordersName, err := domain.RepositoryNameOfRemote("git@github.com:acme/orders.git")
	if err != nil {
		t.Fatal(err)
	}
	billingName, err := domain.RepositoryNameOfRemote("git@github.com:acme/billing.git")
	if err != nil {
		t.Fatal(err)
	}
	ws := config.Workspace{
		Repositories: []domain.RepositoryName{ordersName, billingName},
		RemoteURLs:   []string{"git@github.com:acme/orders.git"},
	}

	res := repositoryClonesCheck(wsDir, ws)
	if res.ok || !strings.Contains(res.fix, "acme/billing") || !strings.Contains(res.fix, "no remote URL recorded") {
		t.Fatalf("want the missing clone reported without indexing an absent remote URL, got %+v", res)
	}
}

func TestDoctorPassesRepositoryClonesWhenEveryListedRepositoryIsUnderTheInferableScanRoot(t *testing.T) {
	home, _ := healthy(t, "")
	root := t.TempDir()
	orders := initDoctorRepo(t, root, "orders", "git@github.com:acme/orders.git")
	initDoctorRepo(t, root, "billing", "https://github.com/acme/billing.git")
	ws := filepath.Join(orders, ".atlas")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := profileYAML("git@github.com:acme/orders.git", "git@github.com:acme/billing.git")
	for f, body := range map[string]string{"workspace.yaml": yaml, "map.json": "{}"} {
		if err := os.WriteFile(filepath.Join(ws, f), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	out, err := runDoctorOn(t, home, ws)
	if err != nil {
		t.Fatalf("all clones present, want exit 0: %v\n%s", err, out)
	}
	if !strings.Contains(out, "pass  Repository clones") || !strings.Contains(out, root) {
		t.Fatalf("want a passing Repository clones line naming the root:\n%s", out)
	}
}

func TestDoctorFindsACoreRepositoryClonedIntoARenamedFolderByItsOrigin(t *testing.T) {
	home, _ := healthy(t, "")
	root := t.TempDir()
	orders := initDoctorRepo(t, root, "orders", "git@github.com:acme/orders.git")
	initDoctorRepo(t, root, "billing-renamed", "https://github.com/acme/billing.git")
	ws := filepath.Join(orders, ".atlas")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := profileYAML("git@github.com:acme/orders.git", "git@github.com:acme/billing.git")
	for f, body := range map[string]string{"workspace.yaml": yaml, "map.json": "{}"} {
		if err := os.WriteFile(filepath.Join(ws, f), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	out, err := runDoctorOn(t, home, ws)
	if err != nil || !strings.Contains(out, "pass  Repository clones") {
		t.Fatalf("doctor on a clone in a renamed folder: err %v, want a passing Repository clones line:\n%s", err, out)
	}
}

func TestDoctorVerifiesClonesUnderTheRecordedScanRootOfALocalOnlyMap(t *testing.T) {
	home, _ := healthy(t, "")
	root := t.TempDir()
	initDoctorRepo(t, root, "orders", "git@github.com:acme/orders.git")
	ws := domain.DefaultWorkspaceDir(home, "acme")
	if err := os.WriteFile(filepath.Join(ws, ".atlas-scan-root"), []byte(root+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runDoctor(t, "acme")
	if err != nil || !strings.Contains(out, "pass  Repository clones") || strings.Contains(out, "cannot be determined") {
		t.Fatalf("want clones verified from the recorded root: %v\n%s", err, out)
	}
}

func TestDoctorReportsExplicitlyWhenTheScanRootCannotBeDetermined(t *testing.T) {
	healthy(t, "")
	out, err := runDoctor(t, "acme")
	if err != nil {
		t.Fatalf("an undeterminable scan root is not itself a blocking failure: %v\n%s", err, out)
	}
	if !strings.Contains(out, "scan root") || !strings.Contains(out, "cannot be determined") || !strings.Contains(out, "Repository clones") {
		t.Fatalf("want an explicit Repository clones report when the root is unknown:\n%s", out)
	}
	if strings.Contains(out, "pass  Repository clones") {
		t.Fatalf("doctor must not silently pass a check it could not run:\n%s", out)
	}
}

func TestDoctorFlagsARegisteredRemoteMapHomeMissingItsWorkspaceFolder(t *testing.T) {
	home, _ := healthy(t, "")
	remote := filepath.Join(t.TempDir(), "map-home")
	if err := os.MkdirAll(remote, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, step := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", remote}, step...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", step, err, out)
		}
	}
	url := "file://localhost" + remote
	orders := []string{"git@github.com:acme/orders.git"}
	listWorkspace(t, home, healthyEntry(home), registryEntry{Name: "work", Home: url, Path: "work", Repositories: orders})
	runCmd = func(name string, args ...string) error {
		if name == "git" && len(args) > 0 && (args[0] == "ls-remote" || args[0] == "clone") {
			return exec.Command(name, args...).Run()
		}
		return nil
	}

	out, err := runDoctor(t)
	if err == nil {
		t.Fatalf("want a blocking doctor failure for the missing Workspace folder:\n%s", out)
	}
	for _, want := range []string{"registered Workspace work", "remote Map home", url, "path work", "workspace.yaml"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
}

func commitDoctorFixture(t *testing.T, repo string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, step := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "files"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, step...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", step, err, out)
		}
	}
}

func localGitCommandsOnly(name string, args ...string) error {
	if name == "git" && len(args) > 0 && (args[0] == "ls-remote" || args[0] == "clone") {
		local := false
		for _, arg := range args {
			local = local || strings.HasPrefix(arg, "file://")
		}
		if !local {
			return errors.New("test refuses a non-local git remote")
		}
		return exec.Command(name, args...).Run()
	}
	return nil
}

func TestDoctorAcceptsRegisteredWorkspaceFoldersAtDedicatedRootAndInRepositoryPath(t *testing.T) {
	home, _ := healthy(t, "")
	base := t.TempDir()
	dedicated := filepath.Join(base, "dedicated")
	inrepo := filepath.Join(base, "inrepo")
	for _, repo := range []string{dedicated, inrepo} {
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("git", "-C", repo, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
			t.Fatalf("git init: %v\n%s", err, out)
		}
	}
	commitDoctorFixture(t, dedicated, map[string]string{"workspace.yaml": profileYAML("git@github.com:acme/orders.git")})
	commitDoctorFixture(t, inrepo, map[string]string{".atlas/workspace.yaml": profileYAML("git@github.com:acme/orders.git")})
	orders := []string{"git@github.com:acme/orders.git"}
	listWorkspace(t, home, healthyEntry(home),
		registryEntry{Name: "dedicated", Home: "file://localhost" + dedicated, Path: ".", Repositories: orders},
		registryEntry{Name: "inrepo", Home: "file://localhost" + inrepo, Path: ".atlas", Repositories: orders})
	runCmd = localGitCommandsOnly

	out, err := runDoctor(t)
	if err != nil {
		t.Fatalf("registered Workspace folders exist, want exit 0: %v\n%s", err, out)
	}
	for _, want := range []string{"registered Workspace dedicated", "registered Workspace inrepo", "contains path"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
}

func TestDoctorFlagsARegisteredMapURLThatDoesNotResolve(t *testing.T) {
	home, _ := healthy(t, "")
	reg := "workspaces:\n  - name: missing\n    home: file://localhost" + filepath.Join(t.TempDir(), "absent") + "\n    path: .\n    repositories:\n      - git@github.com:acme/orders.git\n"
	if err := os.WriteFile(filepath.Join(home, ".atlas", "workspaces.yaml"), []byte(reg), 0o644); err != nil {
		t.Fatal(err)
	}
	runCmd = localGitCommandsOnly

	out, err := runDoctor(t)
	if err == nil || !strings.Contains(out, "registered Workspace missing") || !strings.Contains(out, "does not resolve") {
		t.Fatalf("want the registered Map URL flagged as non-resolving, got %v\n%s", err, out)
	}
}

func TestDoctorWithANameChecksThatWorkspaceOnly(t *testing.T) {
	healthy(t, "")
	if out, err := runDoctor(t, "ghost"); err == nil || !strings.Contains(err.Error(), "ghost") || !strings.Contains(err.Error(), "acme") {
		t.Errorf("an unknown name should fail naming the listed Workspaces, got %v\n%s", err, out)
	}
	if out, err := runDoctor(t, "acme"); err != nil || strings.Count(out, "pass  Workspace ") != 1 {
		t.Errorf("want exactly the acme Workspace checked, got %v\n%s", err, out)
	}
}

func TestDoctorReportsUnitsWithoutComponentsWithAKindSpecificHint(t *testing.T) {
	home, _ := healthy(t, "")
	mapJSON := `{"units":[
	 {"key":"acme/api","components":[{"key":"acme/api/app"}],"facts":[{"source":{"extractor":"gomod"}}]},
	 {"key":"acme/desk","components":[],"facts":[{"source":{"extractor":"cargo"}},{"source":{"extractor":"tauri"}}]},
	 {"key":"acme/mobile","components":[],"facts":[{"source":{"extractor":"pub"}}]},
	 {"key":"acme/crate","components":[],"facts":[{"source":{"extractor":"cargo"}}]},
	 {"key":"acme/misc","components":[],"facts":[{"source":{"extractor":"npm"}}]}]}`
	ws := domain.DefaultWorkspaceDir(home, "acme")
	if err := os.WriteFile(filepath.Join(ws, "map.json"), []byte(mapJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runDoctor(t)
	if err != nil {
		t.Fatalf("a Unit without Components must not fail doctor: %v\n%s", err, out)
	}
	for _, want := range []string{"Units without Components", "acme/desk", "Tauri", "acme/misc"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	for _, not := range []string{"acme/mobile", "acme/crate"} { // Flutter and Rust-crate Units are expected whole (ADR 0008)
		if strings.Contains(out, not) {
			t.Errorf("%s must not be warned about:\n%s", not, out)
		}
	}
	if strings.Contains(out, "acme/api") {
		t.Errorf("a Unit with Components must not be reported:\n%s", out)
	}
}

func TestDoctorPassesUnitComponentsCheckWhenEveryUnitHasComponents(t *testing.T) {
	home, _ := healthy(t, "")
	ws := domain.DefaultWorkspaceDir(home, "acme")
	if err := os.WriteFile(filepath.Join(ws, "map.json"), []byte(`{"units":[{"key":"acme/api","components":[{"key":"acme/api/app"}]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ := runDoctor(t)
	if strings.Contains(out, "Units without Components") && !strings.Contains(out, "pass  Units without Components") {
		t.Errorf("want a pass line or none:\n%s", out)
	}
}

func TestDoctorWarnsWhenHistoryShowsIDsButNoPatternIsSet(t *testing.T) {
	home, _ := healthy(t, "")
	old := pullRequests
	pullRequests = func(domain.RepositoryName, string, string) ([]ports.PullRequest, string, error) {
		return nil, "", errors.New("no access")
	}
	defer func() { pullRequests = old }()
	root := t.TempDir()
	orders := initDoctorRepo(t, root, "orders", "git@github.com:acme/orders.git")
	for _, s := range []string{"acme-1a2b a", "Acme-3c4d b", "acme-5e6f c"} {
		if out, err := exec.Command("git", "-C", orders, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", s).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	ws := filepath.Join(orders, ".atlas")
	os.MkdirAll(ws, 0o755)
	for f, body := range map[string]string{"workspace.yaml": profileYAML("git@github.com:acme/orders.git"), "map.json": "{}"} {
		os.WriteFile(filepath.Join(ws, f), []byte(body), 0o644)
	}

	out, err := runDoctorOn(t, home, ws)
	if err != nil {
		t.Fatalf("a warning must not fail doctor: %v\n%s", err, out)
	}
	if !strings.Contains(out, "warn  Requirement pattern") || !strings.Contains(out, "acme-1a2b") {
		t.Fatalf("want a warning naming the proposal:\n%s", out)
	}
}

// listWorkspace replaces the Workspace list with entries, as setup or join would write it.
func listWorkspace(t *testing.T, home string, entries ...registryEntry) {
	t.Helper()
	if err := (registry{Workspaces: entries}).write(home); err != nil {
		t.Fatal(err)
	}
}

func TestDoctorFailsWhenAListedMapHomeIsNotTheMapFoldersOrigin(t *testing.T) {
	home, _ := healthy(t, "")
	ws := domain.DefaultWorkspaceDir(home, "acme")
	// This test is about home matching, not remote contents: clones look like a dedicated Map root.
	runCmd = func(name string, args ...string) error {
		if name == "git" && len(args) > 0 && args[0] == "clone" {
			dest := args[len(args)-1]
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(dest, "workspace.yaml"), []byte(profileYAML("git@github.com:acme/orders.git")), 0o644)
		}
		return nil
	}
	if out, err := exec.Command("git", "-C", ws, "remote", "add", "origin", "git@github.com:acme/teamigo.git").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	// The mistyped URL from the ticket, listed without any check.
	listWorkspace(t, home, registryEntry{Name: "acme", Home: "git@github.com:acme/teamigo-hub.git", Path: "."})
	out, err := runDoctor(t)
	if err == nil || !strings.Contains(out, "teamigo-hub") || !strings.Contains(out, "atlas join git@github.com:acme/teamigo.git") {
		t.Errorf("want the mismatch and the corrected join command, got %v\n%s", err, out)
	}
	listWorkspace(t, home, registryEntry{Name: "acme", Home: "https://github.com/acme/teamigo", Path: "."})
	if out, err := runDoctor(t); err != nil {
		t.Errorf("the same remote in another spelling, want pass: %v\n%s", err, out)
	}
}

// healthyEntry is how setup lists the healthy machine's local acme Workspace.
func healthyEntry(home string) registryEntry {
	return registryEntry{Name: "acme", Home: domain.DefaultWorkspaceDir(home, "acme"), Path: "."}
}

// runDoctorOn lists dir as the Workspace "target" beside the healthy acme one and checks only it.
func runDoctorOn(t *testing.T, home, dir string) (string, error) {
	t.Helper()
	listWorkspace(t, home, healthyEntry(home), registryEntry{Name: "target", Home: dir, Path: "."})
	return runDoctor(t, "target")
}

func TestDoctorFailsWhenTheSkillWasWrittenByAnotherAtlasVersion(t *testing.T) {
	home, _ := healthy(t, "")
	skill := filepath.Join(home, ".claude/skills/atlas/SKILL.md")
	body, _ := os.ReadFile(skill)
	version := harness.InstalledVersion(string(body))
	if version == "" {
		t.Fatal("atlas install should stamp the skill with its version")
	}
	old := strings.Replace(string(body), "atlas-version: "+version+" ", "atlas-version: v0.0.1 ", 1)
	if err := os.WriteFile(skill, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runDoctor(t)
	if err == nil || !strings.Contains(out, "written by atlas v0.0.1") || !strings.Contains(out, "run `atlas install`") {
		t.Errorf("want a version mismatch pointing at atlas install, got %v\n%s", err, out)
	}
	// A skill installed before the stamp existed is stale too.
	unstamped := strings.Replace(old, "<!-- atlas-version: v0.0.1 -->\n", "", 1)
	if err := os.WriteFile(skill, []byte(unstamped), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := runDoctor(t); err == nil || !strings.Contains(out, "no version stamp") {
		t.Errorf("want an unstamped-skill failure, got %v\n%s", err, out)
	}
}

func TestDoctorPointsAV016MachineAtAtlasSetup(t *testing.T) {
	home, _ := healthy(t, "")
	// The v0.16 skill baked the Workspace into a Config section.
	skill := filepath.Join(home, ".claude/skills/atlas/SKILL.md")
	v016 := "---\nname: atlas\n---\n\n# Atlas\n\n## Config\n\n- Map repository: none (local-only)\n- Workspace: `shop`\n- Workspace folder: `" + home + "/.atlas/shop/shop`\n"
	if err := os.WriteFile(skill, []byte(v016), 0o644); err != nil {
		t.Fatal(err)
	}
	// The v0.16 Map folder layout, ~/.atlas/<name>/<name>.
	legacy := filepath.Join(home, ".atlas", "shop", "shop")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "workspace.yaml"), []byte(profileYAML("git@github.com:acme/shop.git")), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runDoctor(t)
	if err == nil {
		t.Fatalf("want failure, got pass:\n%s", out)
	}
	for _, want := range []string{"Workspace-specific skill of atlas v0.16 for Workspace shop", legacy + " is the v0.16 Map folder layout", "atlas setup <folder of clones> --name shop"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
}

func TestMapFolderFindsTheInRepositoryMapHostClonedIntoARenamedFolder(t *testing.T) {
	root := t.TempDir()
	host := initDoctorRepo(t, root, "orders-renamed", "git@github.com:acme/orders.git")
	e := registryEntry{Name: "acme", Home: "https://github.com/acme/orders.git", Path: ".atlas", Root: root}
	if got, want := e.mapFolder(t.TempDir()), filepath.Join(host, ".atlas"); got != want {
		t.Fatalf("mapFolder of %+v = %s, want %s", e, got, want)
	}
}
