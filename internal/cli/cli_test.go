package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apoema/atlas/internal/cli"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixture builds a clone of acme/orders under a root and a Workspace folder; it returns the commit SHA.
func fixture(t *testing.T) (root, ws, sha string) {
	root, ws = t.TempDir(), t.TempDir()
	repo := filepath.Join(root, "orders")
	git(t, root, "init", "-q", "-b", "main", repo)
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	write(t, filepath.Join(repo, "src/lib.rs"), "")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\n")
	return root, ws, git(t, repo, "rev-parse", "HEAD")
}

func atlas(root, ws string) (int, string) {
	var errb bytes.Buffer
	code := cli.Run([]string{"scan", "--root", root, "--workspace", ws}, &errb)
	return code, errb.String()
}

func TestScanWritesMapWithStampedExtractedFacts(t *testing.T) {
	root, ws, sha := fixture(t)
	if code, err := atlas(root, ws); code != 0 || err != "" {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key, DisplayName, Kind string
			Facts                  []struct {
				Provenance string
				Source     struct{ Repository, SHA string }
			}
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 1 {
		t.Fatal(err, string(raw))
	}
	u := m.Units[0]
	if u.Key != "acme/orders" || u.DisplayName != "orders-api" || u.Kind != "Library" {
		t.Fatalf("%+v", u)
	}
	if f := u.Facts[0]; f.Provenance != "Extracted" || f.Source.Repository != "acme/orders" || f.Source.SHA != sha {
		t.Fatalf("%+v", f)
	}
	idx, _ := os.ReadFile(filepath.Join(ws, "INDEX.md"))
	page, err := os.ReadFile(filepath.Join(ws, "units", "acme__orders.md"))
	if err != nil || !strings.Contains(string(idx), "orders-api") || !strings.Contains(string(page), sha) {
		t.Fatalf("%s\n%s %v", idx, page, err)
	}
}

func TestScanIsDeterministic(t *testing.T) {
	root, ws, _ := fixture(t)
	atlas(root, ws)
	a, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	atlas(root, ws)
	b, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	if !bytes.Equal(a, b) {
		t.Fatal("map.json differs between scans")
	}
}

func TestScanReadsDefaultBranchNotWorkingTree(t *testing.T) {
	root, ws, sha := fixture(t)
	write(t, filepath.Join(root, "orders", "Cargo.toml"), "[package]\nname = \"dirty\"\n")
	atlas(root, ws)
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	if !strings.Contains(string(raw), "orders-api") || !strings.Contains(string(raw), sha) {
		t.Fatal(string(raw))
	}
}

func TestMissingCloneIsReportedWithExit1(t *testing.T) {
	root, ws, _ := fixture(t)
	write(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\n  - https://github.com/acme/ghost.git\n")
	code, err := atlas(root, ws)
	if code != 1 || !strings.Contains(err, "acme/ghost") {
		t.Fatal(code, err)
	}
}

func TestInvalidOrMissingWorkspaceYaml(t *testing.T) {
	root, ws, _ := fixture(t)
	write(t, filepath.Join(ws, "workspace.yaml"), "repositories: []\n")
	if code, err := atlas(root, ws); code != 1 || !strings.Contains(err, "workspace.yaml") || !strings.Contains(err, "repositories") {
		t.Fatal(code, err)
	}
	if code, err := atlas(root, t.TempDir()); code != 1 || !strings.Contains(err, "workspace.yaml") {
		t.Fatal(code, err)
	}
}

func TestUsage(t *testing.T) {
	var errb bytes.Buffer
	if cli.Run([]string{"scan"}, &errb) != 1 || !strings.Contains(errb.String(), "usage") {
		t.Fatal(errb.String())
	}
}

func TestTwoRepositoriesLinkedByGitDependencyWithPin(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\n[dependencies]\n"+
		"billing-client = { git = \"git@github.com:acme/billing.git\", tag = \"v1.2.0\" }\n"+
		"acme-ghost = \"0.3\"\nserde = \"1.0\"\n")
	git(t, repo, "commit", "-qam", "deps")
	bill := filepath.Join(root, "billing")
	git(t, root, "init", "-q", "-b", "main", bill)
	write(t, filepath.Join(bill, "Cargo.toml"), "[workspace]\nmembers = [\"crates/*\"]\n")
	write(t, filepath.Join(bill, "crates/billing-client/Cargo.toml"), "[package]\nname = \"billing-client\"\n")
	git(t, bill, "add", ".")
	git(t, bill, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\n  - git@github.com:acme/billing.git\n"+
		"internal:\n  prefixes: [acme-]\n  git_orgs: [acme]\n")
	if code, err := atlas(root, ws); code != 0 || err != "" {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key               string
			Components        []struct{ Key string }
			DependsOn         []struct{ To, Pin string }
			ExternalLibraries []struct{ Name, Pin string }
			UnresolvedUses    []struct{ Name, Pin string }
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 2 {
		t.Fatal(err, string(raw))
	}
	b, o := m.Units[0], m.Units[1]
	if b.Key != "acme/billing" || len(b.Components) != 1 || b.Components[0].Key != "acme/billing/crates/billing-client" {
		t.Fatalf("%+v", b)
	}
	if len(o.DependsOn) != 1 || o.DependsOn[0].To != "acme/billing" || o.DependsOn[0].Pin != "v1.2.0" ||
		len(o.ExternalLibraries) != 1 || o.ExternalLibraries[0].Name != "serde" ||
		len(o.UnresolvedUses) != 1 || o.UnresolvedUses[0].Name != "acme-ghost" {
		t.Fatalf("%+v", o)
	}
}

func TestFlutterAppDependsOnPinnedGitPackage(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	mk := func(name string, files map[string]string) {
		dir := filepath.Join(root, name)
		git(t, root, "init", "-q", "-b", "main", dir)
		for p, c := range files {
			write(t, filepath.Join(dir, p), c)
		}
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-q", "-m", "init")
	}
	mk("shop", map[string]string{
		"pubspec.yaml":  "name: shop_app\ndependencies:\n  flutter:\n    sdk: flutter\n  acme_core:\n    git:\n      url: git@github.com:acme/core.git\n      ref: v2.0.0\n  http: ^1.0.0\n",
		"lib/main.dart": "",
	})
	mk("core", map[string]string{"pubspec.yaml": "name: acme_core\n", "lib/core.dart": ""})
	write(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/shop.git\n  - git@github.com:acme/core.git\n"+
		"internal:\n  prefixes: [acme_]\n  git_orgs: [acme]\n")
	if code, err := atlas(root, ws); code != 0 || err != "" {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key, Kind         string
			DependsOn         []struct{ To, Pin string }
			ExternalLibraries []struct{ Name, Pin string }
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 2 {
		t.Fatal(err, string(raw))
	}
	c, s := m.Units[0], m.Units[1]
	if c.Key != "acme/core" || c.Kind != "Library" || s.Kind != "App" ||
		len(s.DependsOn) != 1 || s.DependsOn[0].To != "acme/core" || s.DependsOn[0].Pin != "v2.0.0" ||
		len(s.ExternalLibraries) != 1 || s.ExternalLibraries[0].Name != "http" {
		t.Fatalf("%+v", m.Units)
	}
}

func TestRequirementHistoryFromCommitMessages(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "Cargo.toml"), "[workspace]\nmembers = [\"crates/*\"]\n")
	write(t, filepath.Join(repo, "crates/billing/Cargo.toml"), "[package]\nname = \"billing\"\n")
	write(t, filepath.Join(repo, "crates/ledger/Cargo.toml"), "[package]\nname = \"ledger\"\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "REQ-1 workspace")
	write(t, filepath.Join(repo, "crates/billing/src.rs"), "x")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "Add invoices", "-m", "Implements REQ-7 and REQ-8.")
	write(t, filepath.Join(repo, "crates/ledger/src.rs"), "x")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "no id here")
	write(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\nrequirements:\n  pattern: 'REQ-[0-9]+'\n")
	if code, err := atlas(root, ws); code != 0 || err != "" {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		RequirementHistory struct {
			Source  string
			Partial bool
		}
		Units []struct {
			Requirements []struct {
				ID, Source string
				Commits    []string
			}
			Components []struct {
				Key          string
				Requirements []struct{ ID string }
			}
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 1 {
		t.Fatal(err, string(raw))
	}
	if m.RequirementHistory.Source != "commit" || !m.RequirementHistory.Partial {
		t.Fatalf("%+v", m.RequirementHistory)
	}
	u := m.Units[0]
	ids := ""
	for _, r := range u.Requirements {
		if r.Source != "commit" || len(r.Commits) != 1 {
			t.Fatalf("%+v", r)
		}
		ids += r.ID + " "
	}
	if ids != "REQ-1 REQ-7 REQ-8 " {
		t.Fatal(ids)
	}
	for _, c := range u.Components {
		got := ""
		for _, r := range c.Requirements {
			got += r.ID + " "
		}
		want := map[string]string{"acme/orders/crates/billing": "REQ-1 REQ-7 REQ-8 ", "acme/orders/crates/ledger": "REQ-1 "}[c.Key]
		if got != want {
			t.Fatalf("%s: %q want %q", c.Key, got, want)
		}
	}
	page, _ := os.ReadFile(filepath.Join(ws, "units", "acme__orders.md"))
	if !strings.Contains(string(page), "Requirement history") {
		t.Fatal(string(page))
	}
}

func TestNoPatternMeansNoRequirementHistory(t *testing.T) {
	root, ws, _ := fixture(t)
	atlas(root, ws)
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	if !strings.Contains(string(raw), `"requirementHistory": null`) {
		t.Fatal(string(raw))
	}
}

func TestInvalidRequirementPatternIsReported(t *testing.T) {
	root, ws, _ := fixture(t)
	write(t, filepath.Join(ws, "workspace.yaml"), "repositories:\n  - git@github.com:acme/orders.git\nrequirements:\n  pattern: '['\n")
	if code, err := atlas(root, ws); code != 1 || !strings.Contains(err, "requirements.pattern") {
		t.Fatal(code, err)
	}
}
