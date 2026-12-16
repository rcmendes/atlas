package maven_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/maven"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/testutil"
)

func view(tree map[string]string) testutil.FileTree {
	return testutil.FileTree{Repo: "acme/shop", Rev: "abc123", Tree: tree}
}

func pom(artifact, packaging, body string) string {
	p := ""
	if packaging != "" {
		p = "<packaging>" + packaging + "</packaging>"
	}
	return `<project><groupId>com.acme</groupId><artifactId>` + artifact + `</artifactId>` + p + body + `</project>`
}

func dep(artifact string) string {
	return `<dependencies><dependency><groupId>com.acme</groupId><artifactId>` + artifact + `</artifactId></dependency></dependencies>`
}

const bootPlugin = `<build><plugins><plugin><groupId>org.springframework.boot</groupId><artifactId>spring-boot-maven-plugin</artifactId></plugin></plugins></build>`

func modules(names ...string) string {
	s := "<modules>"
	for _, n := range names {
		s += "<module>" + n + "</module>"
	}
	return s + "</modules>"
}

func multiModule() map[string]string {
	return map[string]string{
		"pom.xml":             pom("shop-parent", "pom", modules("core", "persistence", "api", "tools")),
		"core/pom.xml":        pom("shop-core", "", ""),
		"persistence/pom.xml": pom("shop-persistence", "", dep("shop-core")),
		"api/pom.xml":         pom("shop-api", "", dep("shop-persistence")+bootPlugin),
		"tools/pom.xml":       pom("shop-tools", "", ""),
	}
}

func extract(t *testing.T, tree map[string]string) []domain.UnitFact {
	t.Helper()
	got, err := maven.Extractor{}.Extract(view(tree), nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func componentPaths(u domain.UnitFact) []string {
	var out []string
	for _, c := range u.Components {
		out = append(out, c.Path)
	}
	return out
}

func TestRunningModuleIsServiceUnitAndInternalModulesAreItsComponents(t *testing.T) {
	var x ports.Extractor = maven.Extractor{}
	got := extract(t, multiModule())
	if x.Name() != "maven" || x.Stage() != ports.Structure {
		t.Fatalf("name %q stage %v", x.Name(), x.Stage())
	}
	if len(got) != 1 {
		t.Fatalf("got %d units, want 1: %+v", len(got), got)
	}
	u := got[0]
	if u.UnitKey != "acme/shop/api" || u.Path != "api" || u.DisplayName != "shop-api" || u.Kind != domain.Service || u.Provenance != domain.Extracted {
		t.Fatalf("unit = %+v", u)
	}
	if want := (domain.Source{Repository: "acme/shop", SHA: "abc123", Extractor: "maven", Location: "api/pom.xml"}); u.Source != want {
		t.Fatalf("source = %+v, want %+v", u.Source, want)
	}
	if want := []string{"../core", "../persistence", "../tools"}; !reflect.DeepEqual(componentPaths(u), want) {
		t.Fatalf("component paths = %v, want %v", componentPaths(u), want)
	}
	c := u.Components[0]
	if c.Key != "acme/shop/core" || c.DisplayName != "shop-core" || c.Provenance != domain.Extracted ||
		c.Source.Location != "core/pom.xml" {
		t.Fatalf("component = %+v", c)
	}
}

func TestNoPomYieldsNothing(t *testing.T) {
	if got := extract(t, map[string]string{"README.md": ""}); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestModulesWithoutARunningModuleHangOffTheRootAsLibraryUnit(t *testing.T) {
	got := extract(t, map[string]string{
		"pom.xml":       pom("kit-parent", "pom", modules("a", "b")),
		"a/pom.xml":     pom("kit-a", "", ""),
		"b/pom.xml":     pom("kit-b", "", dep("kit-a")),
		"x/pom.xml":     pom("other", "", ""),
		"y/src/pom.xml": pom("sample", "", ""), // test data under src is not a module
	})
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	byKey := map[domain.UnitKey]domain.UnitFact{}
	for _, u := range got {
		byKey[u.UnitKey] = u
	}
	root := byKey["acme/shop"]
	if root.Kind != domain.Library || !reflect.DeepEqual(componentPaths(root), []string{"a", "b"}) {
		t.Fatalf("root = %+v", root)
	}
	if o := byKey["acme/shop/x"]; o.Kind != domain.Library || len(o.Components) != 0 {
		t.Fatalf("other = %+v", o)
	}
}

func TestExecutablePackagingOrPluginMakesModuleRunning(t *testing.T) {
	cases := map[string]string{
		"war packaging":   pom("m", "war", ""),
		"quarkus plugin":  pom("m", "", `<build><plugins><plugin><artifactId>quarkus-maven-plugin</artifactId></plugin></plugins></build>`),
		"jar mainClass":   pom("m", "", `<build><plugins><plugin><artifactId>maven-jar-plugin</artifactId><configuration><archive><manifest><mainClass>com.acme.Main</mainClass></manifest></archive></configuration></plugin></plugins></build>`),
		"shade mainClass": pom("m", "", `<build><plugins><plugin><artifactId>maven-shade-plugin</artifactId><configuration><transformers><transformer><mainClass>x.Y</mainClass></transformer></transformers></configuration></plugin></plugins></build>`),
	}
	for name, p := range cases {
		got := extract(t, map[string]string{"pom.xml": p})
		if len(got) != 1 || got[0].Kind != domain.Service {
			t.Errorf("%s: got %+v, want one Service unit", name, got)
		}
	}
	notRunning := map[string]string{
		"plain jar":          pom("m", "", ""),
		"plugin management":  pom("m", "", `<build><pluginManagement><plugins><plugin><artifactId>spring-boot-maven-plugin</artifactId></plugin></plugins></pluginManagement></build>`),
		"jar plugin no main": pom("m", "", `<build><plugins><plugin><artifactId>maven-jar-plugin</artifactId></plugin></plugins></build>`),
	}
	for name, p := range notRunning {
		got := extract(t, map[string]string{"pom.xml": p})
		if len(got) != 1 || got[0].Kind != domain.Library {
			t.Errorf("%s: got %+v, want one Library unit", name, got)
		}
	}
}

func TestDockerfileEntryPointMarksModuleRunningWhenPackagingDoesNot(t *testing.T) {
	tree := multiModule()
	tree["api/pom.xml"] = pom("shop-api", "", dep("shop-persistence"))
	if got := extract(t, tree); len(got) != 1 || got[0].Kind != domain.Library || got[0].UnitKey != "acme/shop" {
		t.Fatalf("without a Dockerfile: %+v", got)
	}
	tree["api/Dockerfile"] = "FROM eclipse-temurin:21-jre\nCOPY target/app.jar /app.jar\nENTRYPOINT [\"java\", \"-jar\", \"/app.jar\"]\n"
	got := extract(t, tree)
	if len(got) != 1 || got[0].UnitKey != "acme/shop/api" || got[0].Kind != domain.Service ||
		!reflect.DeepEqual(componentPaths(got[0]), []string{"../core", "../persistence", "../tools"}) {
		t.Fatalf("with a Dockerfile entry point: %+v", got)
	}
	tree["api/Dockerfile"] = "FROM eclipse-temurin:21-jre\nCOPY target/app.jar /app.jar\n"
	if got := extract(t, tree); got[0].Kind != domain.Library {
		t.Fatalf("a Dockerfile without an entry point must not mark it running: %+v", got)
	}
}

func TestDockerfileNeverMarksAnAggregatorOrAFolderWithoutAModule(t *testing.T) {
	entry := "FROM eclipse-temurin:21-jre\nENTRYPOINT [\"java\", \"-jar\", \"/app.jar\"]\n"
	for _, path := range []string{"Dockerfile", "docker/Dockerfile"} {
		tree := multiModule()
		tree["api/pom.xml"] = pom("shop-api", "", dep("shop-persistence"))
		tree[path] = entry
		got := extract(t, tree)
		if len(got) != 1 || got[0].Kind != domain.Library || got[0].UnitKey != "acme/shop" || len(got[0].Components) != 4 {
			t.Fatalf("%s must mark no module running: %+v", path, got)
		}
	}
}

func TestExternalEntityIsNeverResolved(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(secret, []byte("TOP-SECRET-CONTENT"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := `<?xml version="1.0"?>
<!DOCTYPE project [<!ENTITY xxe SYSTEM "file://` + secret + `">]>
<project><groupId>com.acme</groupId><artifactId>&xxe;</artifactId>` + bootPlugin + `</project>`
	got, err := maven.Extractor{}.Extract(view(map[string]string{"pom.xml": p}), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	if s := strings.Join([]string{got[0].DisplayName, string(got[0].UnitKey)}, "|"); strings.Contains(s, "TOP-SECRET") {
		t.Fatalf("entity was resolved: %q", s)
	}
}

func TestOverCapPomsAreSkippedWithAWarningAndTheScanContinues(t *testing.T) {
	huge := pom("big", "", "<!--"+strings.Repeat("x", 2<<20)+"-->")
	deep := pom("deep", "", strings.Repeat("<a>", 200)+strings.Repeat("</a>", 200))
	tree := multiModule()
	tree["big/pom.xml"] = huge
	tree["deep/pom.xml"] = deep
	tree["pom.xml"] = pom("shop-parent", "pom", modules("core", "persistence", "api", "tools", "big", "deep"))
	got, err := maven.Extractor{}.Extract(view(tree), nil)
	var warns ports.Warnings
	if !errors.As(err, &warns) || len(warns) != 2 {
		t.Fatalf("err = %v, want 2 warnings", err)
	}
	if !strings.HasPrefix(warns[0], "big/pom.xml") || !strings.HasPrefix(warns[1], "deep/pom.xml") {
		t.Fatalf("warnings = %v", warns)
	}
	if len(got) != 1 || got[0].UnitKey != "acme/shop/api" || len(got[0].Components) != 3 {
		t.Fatalf("the rest of the scan must continue: %+v", got)
	}
}

func TestMalformedPomIsSkippedWithAWarning(t *testing.T) {
	tree := multiModule()
	tree["tools/pom.xml"] = "<project><artifactId>x</project>"
	got, err := maven.Extractor{}.Extract(view(tree), nil)
	var warns ports.Warnings
	if !errors.As(err, &warns) || len(warns) != 1 || len(got) != 1 {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestRescanOfUnchangedTreeIsIdentical(t *testing.T) {
	a := extract(t, multiModule())
	b := extract(t, multiModule())
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("scans differ:\n%+v\n%+v", a, b)
	}
}
