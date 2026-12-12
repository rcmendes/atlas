package npm_test

import (
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/npm"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/testutil"
)

func extract(t *testing.T, tree map[string]string) []domain.UnitFact {
	t.Helper()
	got, err := npm.Extractor{}.Extract(ports.Filtered(testutil.FileTree{Repo: "acme/web", Rev: "abc", Tree: tree}, nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func deps(u domain.UnitFact) map[string]domain.Dependency {
	m := map[string]domain.Dependency{}
	for _, d := range u.Dependencies {
		m[d.Name] = d
	}
	return m
}

func TestSinglePackageIsOneUnit(t *testing.T) {
	got := extract(t, map[string]string{
		"package.json": `{"name":"web","dependencies":{"react":"^18"}}`,
		"README.md":    "",
	})
	if len(got) != 1 || got[0].UnitKey != "acme/web" || got[0].DisplayName != "web" || got[0].Kind != domain.Library ||
		got[0].Provenance != domain.Extracted || got[0].Source.Extractor != "npm" || got[0].Source.SHA != "abc" {
		t.Fatalf("%+v", got)
	}
	if d := deps(got[0])["react"]; d.Kind != domain.RegistryDependency || d.Pin != "^18" {
		t.Fatalf("%+v", d)
	}
	if len(got[0].Provides) != 1 || got[0].Provides[0].Kind != domain.Package || got[0].Provides[0].Name != "web" ||
		got[0].Provides[0].Provenance != domain.Extracted || got[0].Provides[0].Source.Extractor != "npm" {
		t.Fatalf("%+v", got[0].Provides)
	}
}

func TestBinMakesTool(t *testing.T) {
	got := extract(t, map[string]string{"cli/package.json": `{"name":"cli","bin":{"cli":"./x.js"}}`})
	if len(got) != 1 || got[0].UnitKey != "acme/web/cli" || got[0].Kind != domain.Tool {
		t.Fatalf("%+v", got)
	}
}

func TestNodeWorkspaceArrayMembersBecomeComponents(t *testing.T) {
	got := extract(t, map[string]string{
		"package.json":                  `{"name":"root","private":true,"workspaces":["packages/*","!packages/skip"]}`,
		"package-lock.json":             "{}",
		"packages/api/package.json":     `{"name":"@acme/api","dependencies":{"@acme/billing":"workspace:*","zod":"3"}}`,
		"packages/billing/package.json": `{"name":"@acme/billing"}`,
		"packages/skip/package.json":    `{"name":"skip"}`,
		"packages/noname/package.json":  `{}`,
	})
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	u := got[0]
	if u.UnitKey != "acme/web" || len(u.Components) != 2 || u.Components[0].Key != "acme/web/packages/api" ||
		u.Components[0].DisplayName != "@acme/api" || got[1].UnitKey != "acme/web/packages/skip" {
		t.Fatalf("%+v", got)
	}
	d := deps(u)
	if d["@acme/billing"].Kind != domain.PathDependency || d["@acme/billing"].Component != "acme/web/packages/api" || d["zod"].Pin != "3" {
		t.Fatalf("%+v", d)
	}
	var provided []string
	for _, in := range u.Provides {
		provided = append(provided, in.Name)
	}
	// The root package and each named workspace member are provided packages; the nameless one is not.
	if !reflect.DeepEqual(provided, []string{"root", "@acme/api", "@acme/billing"}) {
		t.Fatalf("%+v", u.Provides)
	}
}

func TestBunWorkspacesObjectFormAndLockfile(t *testing.T) {
	got := extract(t, map[string]string{
		"bun.lock":                    "",
		"package.json":                `{"name":"bunrepo","workspaces":{"packages":["apps/*"]}}`,
		"apps/site/package.json":      `{"name":"site","devDependencies":{"hono":"^4"}}`,
		"node_modules/x/package.json": `{"name":"x"}`,
	})
	if len(got) != 1 || len(got[0].Components) != 1 || got[0].Components[0].Key != "acme/web/apps/site" ||
		deps(got[0])["hono"].Pin != "^4" {
		t.Fatalf("%+v", got)
	}
}

func TestGitDependenciesCarryURLAndTag(t *testing.T) {
	got := extract(t, map[string]string{"package.json": `{"name":"web","dependencies":{
		"a":"github:acme/a#v1.2.0","b":"git+ssh://git@github.com/acme/b.git#v2","c":"acme/c#v3",
		"d":"git@github.com:acme/d.git#v4","e":"npm:real@^1","f":"file:../f"}}`})
	d := deps(got[0])
	for name, want := range map[string][2]string{
		"a": {"https://github.com/acme/a", "v1.2.0"}, "b": {"ssh://git@github.com/acme/b.git", "v2"},
		"c": {"https://github.com/acme/c", "v3"}, "d": {"git@github.com:acme/d.git", "v4"},
	} {
		if d[name].Kind != domain.GitDependency || d[name].GitURL != want[0] || d[name].Pin != want[1] {
			t.Fatalf("%s: %+v", name, d[name])
		}
	}
	if d["real"].Pin != "^1" || d["f"].Kind != domain.PathDependency {
		t.Fatalf("%+v", d)
	}
}

func TestInvalidJSONIsAnError(t *testing.T) {
	_, err := npm.Extractor{}.Extract(testutil.FileTree{Repo: "acme/web", Tree: map[string]string{"package.json": "{"}}, nil)
	if err == nil {
		t.Fatal("want error")
	}
}

func TestTauriWrapperPackageIsNotAUnit(t *testing.T) {
	for _, tree := range []map[string]string{
		{"desktop/package.json": `{"name":"desktop"}`, "desktop/tauri.conf.json": `{}`},
		{"desktop/package.json": `{"name":"desktop"}`, "desktop/src-tauri/tauri.conf.json": `{}`},
	} {
		if got := extract(t, tree); len(got) != 0 {
			t.Fatalf("%v: %+v", tree, got)
		}
	}
}
