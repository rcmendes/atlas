package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
)

func TestScanRefusesACoreRepositoryUnderAnyProfilesExclusion(t *testing.T) {
	for _, tc := range []struct {
		name     string
		profiles []cli.WorkspaceProfile
		want     []string
	}{
		{"excluded Git owner in another profile", []cli.WorkspaceProfile{
			{Name: "main", Core: []string{"git@github.com:acme/orders.git", "https://gitlab.com/acme/vendored/lib.git"}},
			{Name: "guard", Core: []string{"git@github.com:acme/hub.git"}, ExcludedOwners: []string{"gitlab.com/acme/vendored"}},
		}, []string{"acme/vendored/lib", `"main"`, "excluded Git owner gitlab.com/acme/vendored", `"guard"`}},
		{"excluded name glob in the same profile", []cli.WorkspaceProfile{
			{Name: "main", Core: []string{"git@github.com:acme/orders.git", "git@github.com:acme/orders-sandbox.git"},
				ExcludedRepositories: []string{"github.com/acme/*-sandbox"}},
		}, []string{"acme/orders-sandbox", `"main"`, `excluded name glob "github.com/acme/*-sandbox"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, ws, _ := fixture(t)
			write(t, filepath.Join(ws, "workspace.yaml"), cli.ProfilesYAML(tc.profiles...))
			code, errOut := atlas(root, ws)
			if code != 1 || !strings.Contains(errOut, "invalid workspace.yaml") {
				t.Fatalf("scan exit %d, want 1 with an invalid workspace.yaml error:\n%s", code, errOut)
			}
			for _, w := range tc.want {
				if !strings.Contains(errOut, w) {
					t.Errorf("stderr lacks %q:\n%s", w, errOut)
				}
			}
		})
	}
}

func TestScanRefusesAnInvalidExclusion(t *testing.T) {
	for _, tc := range []struct {
		name string
		p    cli.WorkspaceProfile
		want string
	}{
		{"owner without a namespace", cli.WorkspaceProfile{Core: []string{"git@github.com:acme/orders.git"}, ExcludedOwners: []string{"github.com"}}, "profiles[0].excluded.owners[0]"},
		{"malformed glob", cli.WorkspaceProfile{Core: []string{"git@github.com:acme/orders.git"}, ExcludedRepositories: []string{"github.com/acme/[x"}}, "profiles[0].excluded.repositories[0]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, ws, _ := fixture(t)
			write(t, filepath.Join(ws, "workspace.yaml"), tc.p.YAML())
			if code, errOut := atlas(root, ws); code != 1 || !strings.Contains(errOut, tc.want) {
				t.Fatalf("scan exit %d, want 1 naming %q:\n%s", code, tc.want, errOut)
			}
		})
	}
}

func TestAPackageUnderAnExcludedGitOwnerIsExternalEvenWithAnOwnPrefix(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\n[dependencies]\n"+
		"acme-vendored = { git = \"https://gitlab.com/acme/vendored/lib.git\", tag = \"v2\" }\n"+
		"acme-ghost = { git = \"https://gitlab.com/acme/ghost.git\" }\n")
	git(t, repo, "commit", "-qam", "deps")
	write(t, filepath.Join(ws, "workspace.yaml"), cli.WorkspaceProfile{Core: []string{"git@github.com:acme/orders.git"},
		Owners: []string{"gitlab.com/acme"}, Prefixes: []string{"acme-"}, ExcludedOwners: []string{"gitlab.com/acme/vendored"}}.YAML())
	if code, err := atlas(root, ws); code != 0 || !cleanRun(err) {
		t.Fatal(code, err)
	}
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Units []struct {
			ExternalLibraries []struct{ Name string }
			UnresolvedUses    []struct{ Name string }
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 1 {
		t.Fatal(err, string(raw))
	}
	u := m.Units[0]
	if len(u.ExternalLibraries) != 1 || u.ExternalLibraries[0].Name != "acme-vendored" {
		t.Errorf("external libraries = %+v, want only acme-vendored", u.ExternalLibraries)
	}
	// acme-ghost proves the own owner still reads as Internal: it has no provider, so it is unresolved.
	if len(u.UnresolvedUses) != 1 || u.UnresolvedUses[0].Name != "acme-ghost" {
		t.Errorf("unresolved uses = %+v, want only acme-ghost", u.UnresolvedUses)
	}
}
