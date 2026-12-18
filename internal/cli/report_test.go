package cli_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/cli"
	"github.com/rcmendes/atlas/internal/config"
)

func initRepo(t *testing.T, root, folder, remote string) string {
	t.Helper()
	dir := filepath.Join(root, folder)
	git(t, root, "init", "-q", "-b", "main", dir)
	if remote != "" {
		git(t, dir, "remote", "add", "origin", remote)
	}
	return dir
}

// writeYAML runs setup's workspace.yaml step: from the clones under root, or, with root "",
// for the one Repository at repo.
func writeYAML(root, ws, repo string) (int, string, string) {
	var out bytes.Buffer
	if err := cli.WriteWorkspaceYAML(root, ws, repo, &out); err != nil {
		return 1, out.String(), err.Error()
	}
	return 0, out.String(), ""
}

func TestWorkspaceYAMLGeneratesWorkspaceYAMLFromOneLevelOfClones(t *testing.T) {
	root, ws := t.TempDir(), filepath.Join(t.TempDir(), "workspace")
	initRepo(t, root, "orders", "git@github.com:acme/orders.git")
	initRepo(t, root, "billing", "https://github.com/acme/billing.git")
	write(t, filepath.Join(root, "notes", "README.md"), "not a repository")
	initRepo(t, root, "remoteless", "")
	write(t, filepath.Join(root, "a-file.txt"), "ignored")

	code, out, errOut := writeYAML(root, ws, "")
	if code != 0 {
		t.Fatal(code, out, errOut)
	}
	cfg, err := config.Load(ws)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://github.com/acme/billing.git", "git@github.com:acme/orders.git"}
	if strings.Join(cfg.RemoteURLs, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got %q, want %q", cfg.RemoteURLs, want)
	}
	raw, err := os.ReadFile(filepath.Join(ws, "workspace.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"# requirements:", "#   pattern:", "# enrichment:", "#   provider: anthropic"} {
		if !strings.Contains(text, want) {
			t.Errorf("workspace.yaml lacks %q:\n%s", want, text)
		}
	}
	for _, want := range []string{"notes", "not a git repository", "remoteless", "no origin remote"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "a-file.txt") {
		t.Errorf("plain files at the root are not skipped folders:\n%s", out)
	}
}

func TestWorkspaceYAMLFollowsASymlinkToAClone(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	elsewhere := t.TempDir()
	initRepo(t, elsewhere, "orders", "git@github.com:acme/orders.git")
	if err := os.Symlink(filepath.Join(elsewhere, "orders"), filepath.Join(root, "orders-link")); err != nil {
		t.Fatal(err)
	}

	code, _, errOut := writeYAML(root, ws, "")
	if code != 0 {
		t.Fatal(code, errOut)
	}
	cfg, err := config.Load(ws)
	if err != nil || len(cfg.RemoteURLs) != 1 || cfg.RemoteURLs[0] != "git@github.com:acme/orders.git" {
		t.Fatalf("%v %v", cfg.RemoteURLs, err)
	}
}

func TestWorkspaceYAMLWritesOneWorkspaceProfileWithTheDiscoveredRepositories(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	initRepo(t, root, "orders", "git@github.com:acme/orders.git")
	initRepo(t, root, "billing", "git@github.com:acme/billing.git")
	knowledge := initRepo(t, root, "product-docs", "git@github.com:acme/product-docs.git")
	write(t, filepath.Join(knowledge, "GLOSSARY.md"), "**Order**: a purchase\n")
	write(t, filepath.Join(knowledge, "docs", "adr", "0001.md"), "# decision\n")

	code, out, errOut := writeYAML(root, ws, "")
	if code != 0 {
		t.Fatal(code, out, errOut)
	}
	raw, err := os.ReadFile(filepath.Join(ws, "workspace.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]any
	if err := yaml.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	for _, old := range []string{"repositories", "internal", "knowledge"} {
		if _, ok := top[old]; ok || strings.Contains(string(raw), "\n# "+old+":") {
			t.Errorf("workspace.yaml has the old key %q:\n%s", old, raw)
		}
	}
	cfg, err := config.Load(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Profiles) != 1 {
		t.Fatalf("config.Load(setup output).Profiles = %v, want one Workspace profile", cfg.Profiles)
	}
	got := fmt.Sprint(cfg.Profiles[0].Repositories)
	if want := "[acme/billing acme/orders acme/product-docs]"; got != want {
		t.Errorf("profile Core Repositories = %s, want %s", got, want)
	}
	if fmt.Sprint(cfg.Knowledge) != "[acme/product-docs]" {
		t.Errorf("Knowledge = %v, want [acme/product-docs]", cfg.Knowledge)
	}
	for _, want := range []string{"proposed knowledge", "product-docs", "review workspace.yaml"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
}

func TestWorkspaceYAMLOwnsEachRemotesHostAndFullNamespacePath(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	initRepo(t, root, "x", "git@gitlab.com:acme/platform/x.git")
	initRepo(t, root, "orders", "https://github.com/acme/orders.git")
	initRepo(t, root, "external", "git@github.com:other/external.git")

	code, out, errOut := writeYAML(root, ws, "")
	if code != 0 {
		t.Fatal(code, out, errOut)
	}
	cfg, err := config.Load(ws)
	if err != nil || len(cfg.Profiles) != 1 {
		t.Fatalf("config.Load(setup output) = %v profiles, %v; want one Workspace profile", len(cfg.Profiles), err)
	}
	got := fmt.Sprint(cfg.Profiles[0].Owners)
	if want := "[github.com/acme github.com/other gitlab.com/acme/platform]"; got != want {
		t.Errorf("profile Git owners = %s, want %s", got, want)
	}
	if !strings.Contains(out, "gitlab.com/acme/platform") {
		t.Errorf("stdout does not name the inferred Git owners:\n%s", out)
	}
}

func TestWorkspaceYAMLFailsWhenNoUsableRepositoryIsFound(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	write(t, filepath.Join(root, "notes", "README.md"), "not a repository")
	initRepo(t, root, "remoteless", "")

	code, out, errOut := writeYAML(root, ws, "")
	if code != 1 {
		t.Fatal(code, out, errOut)
	}
	if !strings.Contains(errOut, "no git repositories with an origin remote") {
		t.Fatalf("stderr lacks the failure reason:\n%s", errOut)
	}
	if _, err := os.Stat(filepath.Join(ws, "workspace.yaml")); !os.IsNotExist(err) {
		t.Fatal("workspace.yaml was written")
	}
}

func TestWorkspaceYAMLInsideARepositoryWritesItsOwnMap(t *testing.T) {
	repo := initRepo(t, t.TempDir(), "orders", "git@github.com:acme/orders.git")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	t.Chdir(repo)

	if code, out, errOut := writeYAML("", filepath.Join(repo, ".atlas"), repo); code != 0 {
		t.Fatal(code, out, errOut)
	}
	cfg, err := config.Load(filepath.Join(repo, ".atlas"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(cfg.RemoteURLs, "\n") != "git@github.com:acme/orders.git" {
		t.Fatalf("got %q", cfg.RemoteURLs)
	}
	if code, out, errOut := runCLI([]string{"-C", ".atlas", "scan"}, ""); code != 0 {
		t.Fatal(code, out, errOut)
	}
}

func TestWorkspaceYAMLInsideARepositoryWithoutRemoteIsRefused(t *testing.T) {
	repo := initRepo(t, t.TempDir(), "orders", "")
	code, _, errOut := writeYAML("", filepath.Join(repo, ".atlas"), repo)
	if code == 0 || !strings.Contains(errOut, "origin remote") {
		t.Fatal(code, errOut)
	}
}
