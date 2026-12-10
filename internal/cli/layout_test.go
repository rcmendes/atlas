package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readFile(t *testing.T, parts ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRepositoryAndDomainPagesAndInlineComponents(t *testing.T) {
	root, ws, sha := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "README.md"), "hi")
	write(t, filepath.Join(repo, "AGENTS.md"), "hi")
	write(t, filepath.Join(repo, ".atlas.yaml"), "units:\n  - path: .\n    owner: team-a\n    domains: [Billing]\n    components:\n      - path: src\n        name: core\n        domains: [Payments]\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "docs")
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	sha = git(t, repo, "rev-parse", "HEAD")
	r := readFile(t, ws, "repositories", "acme__orders.md")
	for _, want := range []string{"Default branch: main", sha, "Owners: team-a", "AGENTS.md", "README.md", "orders-api"} {
		if !strings.Contains(r, want) {
			t.Errorf("repository page lacks %q:\n%s", want, r)
		}
	}
	if d := readFile(t, ws, "domains", "Billing.md"); !strings.Contains(d, "orders-api") {
		t.Error(d)
	}
	if d := readFile(t, ws, "domains", "Payments.md"); !strings.Contains(d, "core") || !strings.Contains(d, "acme/orders/src") {
		t.Error(d)
	}
	idx := readFile(t, ws, "INDEX.md")
	if !strings.Contains(idx, "  - core (`acme/orders/src`)") {
		t.Error(idx)
	}
	// INDEX columns: name, kind, Domain, Repository, Capabilities ("-" while no Unit profile exists).
	// The Domain column rolls the Component's Payments Domain up with the Unit's direct Billing Domain.
	if !strings.Contains(idx, "- Domain: Billing, Payments - Repository: acme/orders - Capabilities: -") {
		t.Error(idx)
	}
	// The unit page opens with frontmatter and gives each Component its own section.
	page := readFile(t, ws, "units", "acme__orders.md")
	for _, want := range []string{
		"---\nkey: \"acme/orders\"\nname: \"orders-api\"\nkind: \"Library\"\nrepository: \"acme/orders\"",
		"owner: \"team-a\"", "domains: [\"Billing\"]",
		"## Components\n\n### core (`acme/orders/src`)", "- Domain: Payments",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("unit page lacks %q:\n%s", want, page)
		}
	}
}

func TestMovedUnitAndComponentKeepOldKeyAsAlias(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, ".atlas.yaml"), "units:\n  - path: .\n    components:\n      - path: src\n        name: core\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "d")
	atlas(root, ws)
	git(t, repo, "mv", "src", "lib")
	write(t, filepath.Join(repo, ".atlas.yaml"), "units:\n  - path: .\n    components:\n      - path: lib\n        name: core\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "move")
	atlas(root, ws)
	m, page := readMap(t, ws)
	if len(m.Units) != 1 || len(m.Units[0].Components) != 1 || m.Units[0].Components[0].Key != "acme/orders/lib" {
		t.Fatalf("%+v", m.Units)
	}
	raw := readFile(t, ws, "map.json")
	if !strings.Contains(raw, `"aliases": [`) || !strings.Contains(raw, `"acme/orders/src"`) || !strings.Contains(page, "alias `acme/orders/src`") {
		t.Fatalf("%s\n%s", raw, page)
	}
	atlas(root, ws) // aliases persist across further scans
	if again := readFile(t, ws, "map.json"); again != raw {
		t.Fatal("aliases not stable")
	}
}

func TestMovedUnitKeepsOldKeyAsAlias(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	atlas(root, ws)
	if err := os.MkdirAll(filepath.Join(repo, "svc"), 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "mv", "Cargo.toml", "svc/Cargo.toml")
	git(t, repo, "mv", "src", "svc/src")
	git(t, repo, "commit", "-q", "-am", "move")
	atlas(root, ws)
	m, page := readMap(t, ws)
	if len(m.Units) != 1 || m.Units[0].Key != "acme/orders/svc" {
		t.Fatalf("%+v", m.Units)
	}
	raw := readFile(t, ws, "map.json")
	if !strings.Contains(raw, `"aliases": [`) || !strings.Contains(raw, `"acme/orders"`) {
		t.Fatalf("%s\n%s", raw, page)
	}
}
