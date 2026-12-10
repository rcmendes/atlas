package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func runInit(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := cli.RunIO(append([]string{"init"}, args...), strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

func TestInitGeneratesWorkspaceYAMLFromOneLevelOfClones(t *testing.T) {
	root, ws := t.TempDir(), filepath.Join(t.TempDir(), "workspace")
	initRepo(t, root, "orders", "git@github.com:acme/orders.git")
	initRepo(t, root, "billing", "https://github.com/acme/billing.git")
	write(t, filepath.Join(root, "notes", "README.md"), "not a repository")
	initRepo(t, root, "remoteless", "")
	write(t, filepath.Join(root, "a-file.txt"), "ignored")

	code, out, errOut := runInit("--root", root, "--workspace", ws)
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

func TestInitFollowsASymlinkToAClone(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	elsewhere := t.TempDir()
	initRepo(t, elsewhere, "orders", "git@github.com:acme/orders.git")
	if err := os.Symlink(filepath.Join(elsewhere, "orders"), filepath.Join(root, "orders-link")); err != nil {
		t.Fatal(err)
	}

	code, _, errOut := runInit("--root", root, "--workspace", ws)
	if code != 0 {
		t.Fatal(code, errOut)
	}
	cfg, err := config.Load(ws)
	if err != nil || len(cfg.RemoteURLs) != 1 || cfg.RemoteURLs[0] != "git@github.com:acme/orders.git" {
		t.Fatalf("%v %v", cfg.RemoteURLs, err)
	}
}

func TestInitInfersMajorityGitOrgAndProposesKnowledgeVisibly(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	initRepo(t, root, "orders", "git@github.com:acme/orders.git")
	initRepo(t, root, "billing", "git@github.com:acme/billing.git")
	initRepo(t, root, "external", "git@github.com:other/external.git")
	knowledge := initRepo(t, root, "product-docs", "git@github.com:acme/product-docs.git")
	write(t, filepath.Join(knowledge, "GLOSSARY.md"), "**Order**: a purchase\n")
	write(t, filepath.Join(knowledge, "docs", "adr", "0001.md"), "# decision\n")

	code, out, errOut := runInit("--root", root, "--workspace", ws)
	if code != 0 {
		t.Fatal(code, out, errOut)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "workspace.yaml"))
	text := string(raw)
	if !strings.Contains(text, "internal:\n  git_orgs: [acme]\n") {
		t.Fatalf("workspace.yaml lacks inferred git org:\n%s", text)
	}
	if !strings.Contains(text, "knowledge:\n  - git@github.com:acme/product-docs.git") {
		t.Fatalf("knowledge candidate is not listed under knowledge:\n%s", text)
	}
	cfg, err := config.Load(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.InternalOrgs) != 1 || cfg.InternalOrgs[0] != "acme" {
		t.Fatalf("InternalOrgs=%v", cfg.InternalOrgs)
	}
	if len(cfg.Knowledge) != 1 || cfg.Knowledge[0] != "acme/product-docs" {
		t.Fatalf("Knowledge=%v", cfg.Knowledge)
	}
	for _, want := range []string{"inferred internal.git_orgs: acme", "proposed knowledge", "product-docs", "review workspace.yaml"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
}

func TestInitDoesNotInferOrgWithoutAStrictMajority(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	initRepo(t, root, "one", "git@github.com:acme/one.git")
	initRepo(t, root, "two", "git@github.com:acme/two.git")
	initRepo(t, root, "three", "git@github.com:other/three.git")
	initRepo(t, root, "four", "git@github.com:other/four.git")

	code, out, errOut := runInit("--root", root, "--workspace", ws)
	if code != 0 {
		t.Fatal(code, out, errOut)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "workspace.yaml"))
	if strings.Contains(string(raw), "git_orgs: [acme]") {
		t.Fatalf("a 2/4 tie is not most remotes:\n%s", raw)
	}
	if strings.Contains(out, "inferred internal.git_orgs") {
		t.Fatalf("stdout claims an inference:\n%s", out)
	}
}

func TestInitRefusesToOverwriteAndPrintsDiffUnlessForced(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	initRepo(t, root, "orders", "git@github.com:acme/orders.git")
	existing := "repositories:\n  - git@github.com:acme/old.git\n"
	write(t, filepath.Join(ws, "workspace.yaml"), existing)

	code, out, errOut := runInit("--root", root, "--workspace", ws)
	if code != 1 {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, out, errOut)
	}
	for _, want := range []string{"--- existing", "+++ proposed", "-  - git@github.com:acme/old.git", "+  - git@github.com:acme/orders.git"} {
		if !strings.Contains(out, want) {
			t.Errorf("diff stdout lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(errOut, "already exists") || !strings.Contains(errOut, "--force") {
		t.Fatalf("stderr lacks overwrite guidance:\n%s", errOut)
	}
	if raw, _ := os.ReadFile(filepath.Join(ws, "workspace.yaml")); string(raw) != existing {
		t.Fatal("workspace.yaml was overwritten without --force")
	}

	code, _, errOut = runInit("--root", root, "--workspace", ws, "--force")
	if code != 0 {
		t.Fatal(code, errOut)
	}
	cfg, err := config.Load(ws)
	if err != nil || len(cfg.RemoteURLs) != 1 || cfg.RemoteURLs[0] != "git@github.com:acme/orders.git" {
		t.Fatalf("%v %v", cfg.RemoteURLs, err)
	}
}

func TestInitFailsWhenNoUsableRepositoryIsFound(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	write(t, filepath.Join(root, "notes", "README.md"), "not a repository")
	initRepo(t, root, "remoteless", "")

	code, out, errOut := runInit("--root", root, "--workspace", ws)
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

func TestInitInsideARepositoryWritesItsOwnMap(t *testing.T) {
	repo := initRepo(t, t.TempDir(), "orders", "git@github.com:acme/orders.git")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	t.Chdir(repo)

	if code, out, errOut := runInit(); code != 0 {
		t.Fatal(code, out, errOut)
	}
	cfg, err := config.Load(filepath.Join(repo, ".atlas"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(cfg.RemoteURLs, "\n") != "git@github.com:acme/orders.git" {
		t.Fatalf("got %q", cfg.RemoteURLs)
	}
	if code, out, errOut := runCLI([]string{"scan", "--workspace", ".atlas"}, ""); code != 0 {
		t.Fatal(code, out, errOut)
	}
}

func TestInitInsideARepositoryHonoursWorkspaceFlag(t *testing.T) {
	repo := initRepo(t, t.TempDir(), "orders", "git@github.com:acme/orders.git")
	ws := filepath.Join(t.TempDir(), "elsewhere")
	t.Chdir(repo)

	if code, out, errOut := runInit("--workspace", ws); code != 0 {
		t.Fatal(code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(ws, "workspace.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".atlas")); err == nil {
		t.Fatal(".atlas must not be written when --workspace is given")
	}
}

func TestInitInsideARepositoryWithoutRemoteIsRefused(t *testing.T) {
	repo := initRepo(t, t.TempDir(), "orders", "")
	t.Chdir(repo)

	code, _, errOut := runInit()
	if code == 0 || !strings.Contains(errOut, "origin remote") {
		t.Fatal(code, errOut)
	}
}
