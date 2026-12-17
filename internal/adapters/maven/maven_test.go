package maven_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/maven"
	"github.com/rcmendes/atlas/internal/core"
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

func depFrom(group, artifact string) string {
	return `<dependencies><dependency><groupId>` + group + `</groupId><artifactId>` + artifact + `</artifactId></dependency></dependencies>`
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

func TestPublishableModulesAreReportedAsPackageInterfaces(t *testing.T) {
	tree := map[string]string{
		"pom.xml":        pom("shop-parent", "pom", modules("core", "client", "api")),
		"core/pom.xml":   pom("shop-core", "", ""),
		"client/pom.xml": pom("shop-client", "", dep("shop-core")),
		"api/pom.xml":    pom("shop-api", "", dep("shop-core")+bootPlugin),
	}
	got := extract(t, tree)
	if len(got) != 1 {
		t.Fatalf("got %d units, want 1: %+v", len(got), got)
	}
	u := got[0]
	type provided struct {
		name      string
		component domain.ComponentKey
	}
	var gotProvided []provided
	for _, in := range u.Provides {
		if in.Kind != domain.Package || in.Provenance != domain.Extracted {
			t.Fatalf("Interface %+v, want an Extracted package Interface", in)
		}
		gotProvided = append(gotProvided, provided{in.Name, in.Component})
	}
	if len(gotProvided) != 3 || gotProvided[0] != (provided{"com.acme:shop-api", ""}) {
		t.Fatalf("provided %+v", gotProvided)
	}
	for _, p := range gotProvided[1:] {
		found := false
		for _, c := range u.Components {
			found = found || c.Key == p.component
		}
		if p.component == "" || !found {
			t.Fatalf("package Interface %+v names no Component of the Unit: %+v", p, u.Components)
		}
	}
}

func keys(us []core.MapUnit) map[domain.UnitKey]domain.UnitKind {
	out := map[domain.UnitKey]domain.UnitKind{}
	for _, u := range us {
		out[u.Key] = u.Kind
	}
	return out
}

func scanned(t *testing.T, repo domain.RepositoryName, tree map[string]string) []domain.UnitFact {
	t.Helper()
	got, err := maven.Extractor{}.Extract(testutil.FileTree{Repo: repo, Rev: "abc123", Tree: tree}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

var shopTree = map[string]string{
	"pom.xml":        pom("shop-parent", "pom", modules("core", "client", "api")),
	"core/pom.xml":   pom("shop-core", "", ""),
	"client/pom.xml": pom("shop-client", "", dep("shop-core")),
	"api/pom.xml":    pom("shop-api", "", dep("shop-core")+bootPlugin),
}

func ordersTree(consumed string) map[string]string {
	return map[string]string{"pom.xml": pom("orders", "", dep(consumed))}
}

func TestModuleAnotherRepositoryDependsOnBecomesLibraryUnit(t *testing.T) {
	// the client module also depends on a third-party artifact and carries an entry point, which move with it
	tree := map[string]string{
		"pom.xml":        shopTree["pom.xml"],
		"core/pom.xml":   shopTree["core/pom.xml"],
		"client/pom.xml": pom("shop-client", "", `<dependencies><dependency><groupId>com.acme</groupId><artifactId>shop-core</artifactId></dependency><dependency><groupId>org.third</groupId><artifactId>lib</artifactId></dependency></dependencies>`),
		"api/pom.xml":    shopTree["api/pom.xml"],
	}
	shop := scanned(t, "acme/shop", tree)
	if len(shop) != 1 {
		t.Fatalf("got %d shop units, want 1: %+v", len(shop), shop)
	}
	shop[0].EntryPoints = append(shop[0].EntryPoints, domain.EntryPoint{Component: "acme/shop/client", Kind: domain.ExportedAPIEntry, Name: "ShopClient", Source: shop[0].Source})
	orders := scanned(t, "acme/orders", ordersTree("shop-client"))
	c := core.Classifier{Prefixes: []string{"com.acme"}}
	want := map[domain.UnitKey]domain.UnitKind{"acme/shop/api": domain.Service, "acme/shop/client": domain.Library, "acme/orders": domain.Library}
	shopFirst := core.MergeFacts(append(append([]domain.UnitFact{}, shop...), orders...), c)
	ordersFirst := core.MergeFacts(append(append([]domain.UnitFact{}, orders...), shop...), c)
	if !reflect.DeepEqual(shopFirst, ordersFirst) {
		t.Fatalf("the scan order changes the merge:\nshop first:   %+v\norders first: %+v", shopFirst, ordersFirst)
	}
	if !reflect.DeepEqual(keys(shopFirst), want) {
		t.Fatalf("units %v, want %v", keys(shopFirst), want)
	}
	for _, u := range shopFirst {
		switch u.Key {
		case "acme/shop/api":
			if len(u.Components) != 1 || u.Components[0].DisplayName != "shop-core" {
				t.Fatalf("api components %+v, want only shop-core", u.Components)
			}
			if len(u.EntryPoints) != 0 {
				t.Fatalf("api entry points %+v, want none: the entry point moved with the client module", u.EntryPoints)
			}
		case "acme/shop/client":
			if len(u.EntryPoints) != 1 || u.EntryPoints[0].Name != "ShopClient" {
				t.Fatalf("client entry points %+v, want ShopClient", u.EntryPoints)
			}
			if len(u.ExternalLibraries) != 1 || u.ExternalLibraries[0].Name != "org.third:lib" {
				t.Fatalf("client external libraries %+v, want org.third:lib", u.ExternalLibraries)
			}
		case "acme/orders":
			if len(u.DependsOn) != 1 || u.DependsOn[0].To != "acme/shop/client" {
				t.Fatalf("orders depends on %+v, want acme/shop/client", u.DependsOn)
			}
		}
	}
}

func TestModuleNoOtherRepositoryConsumesStaysComponent(t *testing.T) {
	// the consumer's one dependency names an artifact no Repository of the Workspace publishes
	got := core.MergeFacts(append(scanned(t, "acme/shop", shopTree), scanned(t, "acme/orders", ordersTree("somewhere-else"))...), core.Classifier{Prefixes: []string{"com.acme"}})
	want := map[domain.UnitKey]domain.UnitKind{"acme/shop/api": domain.Service, "acme/orders": domain.Library}
	if !reflect.DeepEqual(keys(got), want) {
		t.Fatalf("units %v, want %v", keys(got), want)
	}
	for _, u := range got {
		if u.Key != "acme/shop/api" {
			continue
		}
		var names []string
		for _, c := range u.Components {
			names = append(names, c.DisplayName)
		}
		if !reflect.DeepEqual(names, []string{"shop-client", "shop-core"}) {
			t.Fatalf("api components %v, want shop-client and shop-core", names)
		}
	}
}

func TestModuleDependedOnWithAnotherGroupStaysComponent(t *testing.T) {
	// org.other:shop-client shares an artifact ID with the module com.acme:shop-client but is another artifact
	consumer := map[string]string{"pom.xml": pom("orders", "", depFrom("org.other", "shop-client"))}
	got := core.MergeFacts(append(scanned(t, "acme/shop", shopTree), scanned(t, "acme/orders", consumer)...), core.Classifier{Prefixes: []string{"com.acme"}})
	want := map[domain.UnitKey]domain.UnitKind{"acme/shop/api": domain.Service, "acme/orders": domain.Library}
	if !reflect.DeepEqual(keys(got), want) {
		t.Fatalf("units %v, want %v", keys(got), want)
	}
}

func TestDeployedAndPublishedModuleIsServiceUnitProvidingPackage(t *testing.T) {
	got := core.MergeFacts(append(scanned(t, "acme/shop", shopTree), scanned(t, "acme/orders", ordersTree("shop-api"))...), core.Classifier{Prefixes: []string{"com.acme"}})
	for _, u := range got {
		if u.Key != "acme/shop/api" {
			continue
		}
		if u.Kind != domain.Service {
			t.Fatalf("kind %v, want Service", u.Kind)
		}
		for _, in := range u.Interfaces {
			if in.Kind == domain.Package && in.Name == "com.acme:shop-api" {
				return
			}
		}
		t.Fatalf("interfaces %+v, want package com.acme:shop-api", u.Interfaces)
	}
	t.Fatalf("no api unit in %v", keys(got))
}

func depVersioned(group, artifact, version string) string {
	return `<dependency><groupId>` + group + `</groupId><artifactId>` + artifact + `</artifactId><version>` + version + `</version></dependency>`
}

func mergedOrders(t *testing.T, ordersPom string) core.MapUnit {
	t.Helper()
	facts := append(scanned(t, "acme/shop", shopTree), scanned(t, "acme/orders", map[string]string{"pom.xml": ordersPom})...)
	for _, u := range core.MergeFacts(facts, core.Classifier{Prefixes: []string{"com.acme"}}) {
		if u.Key == "acme/orders" {
			return u
		}
	}
	t.Fatal("no orders unit")
	return core.MapUnit{}
}

func TestInternalDependencyBecomesDependsOnWithItsPin(t *testing.T) {
	direct := mergedOrders(t, pom("orders", "", "<dependencies>"+depVersioned("com.acme", "shop-client", "1.2.3")+"</dependencies>"))
	if want := []core.DependsOn{{To: "acme/shop/client", Pin: "1.2.3"}}; !reflect.DeepEqual(direct.DependsOn, want) {
		t.Fatalf("depends on %+v, want %+v", direct.DependsOn, want)
	}
	// the property is declared after the dependency that uses it
	viaProp := mergedOrders(t, pom("orders", "", "<dependencies>"+depVersioned("com.acme", "shop-client", "${shop.version}")+"</dependencies><properties><shop.version>2.0.1</shop.version></properties>"))
	if want := []core.DependsOn{{To: "acme/shop/client", Pin: "2.0.1"}}; !reflect.DeepEqual(viaProp.DependsOn, want) {
		t.Fatalf("depends on %+v, want %+v", viaProp.DependsOn, want)
	}
	// a property the module's own pom does not define leaves no Pin and marks it unresolved, never the raw placeholder
	missing := mergedOrders(t, pom("orders", "", "<dependencies>"+depVersioned("com.acme", "shop-client", "${inherited.version}")+"</dependencies>"))
	if want := []core.DependsOn{{To: "acme/shop/client", PinUnresolved: true}}; !reflect.DeepEqual(missing.DependsOn, want) {
		t.Fatalf("depends on %+v, want %+v", missing.DependsOn, want)
	}
}

func TestInternalLookingDependencyWithoutProviderIsUnresolvedUse(t *testing.T) {
	u := mergedOrders(t, pom("orders", "", "<dependencies>"+depVersioned("com.acme", "ghost", "0.9")+"</dependencies>"))
	if want := []core.UnresolvedUse{{Name: "com.acme:ghost", Pin: "0.9"}}; !reflect.DeepEqual(u.UnresolvedUses, want) {
		t.Fatalf("unresolved uses %+v, want %+v", u.UnresolvedUses, want)
	}
	if len(u.DependsOn) != 0 {
		t.Fatalf("depends on %+v, want none", u.DependsOn)
	}
}

func TestDependenciesBetweenModulesOfOneUnitAreNotRelationships(t *testing.T) {
	for _, u := range core.MergeFacts(scanned(t, "acme/shop", shopTree), core.Classifier{Prefixes: []string{"com.acme"}}) {
		if len(u.DependsOn) != 0 || len(u.UnresolvedUses) != 0 {
			t.Fatalf("%s depends on %+v, unresolved %+v, want none", u.Key, u.DependsOn, u.UnresolvedUses)
		}
	}
}

func TestModulesOfTheSameRepositoryProduceNoDependencies(t *testing.T) {
	// shop-api, shop-client and shop-core are built by this Repository, so no module reports them as registry Dependencies
	for _, u := range scanned(t, "acme/shop", shopTree) {
		if len(u.Dependencies) != 0 {
			t.Fatalf("%s reports dependencies %+v, want none", u.UnitKey, u.Dependencies)
		}
	}
}

func TestPinIsEmptyWhenAPlaceholderRemains(t *testing.T) {
	for name, version := range map[string]string{"property valued by a placeholder": "${shop.version}", "embedded placeholder": "1.${x}"} {
		body := "<dependencies>" + depVersioned("com.acme", "shop-client", version) + "</dependencies><properties><shop.version>${revision}</shop.version><x>2</x></properties>"
		u := mergedOrders(t, pom("orders", "", body))
		if want := []core.DependsOn{{To: "acme/shop/client", PinUnresolved: true}}; !reflect.DeepEqual(u.DependsOn, want) {
			t.Fatalf("%s: depends on %+v, want %+v", name, u.DependsOn, want)
		}
	}
}

func TestEachInternalDependencyKeepsItsOwnPin(t *testing.T) {
	body := "<dependencies>" + depVersioned("com.acme", "shop-client", "1.0") + depVersioned("com.acme", "shop-api", "2.0") + depVersioned("com.acme", "ghost", "3.0") + "</dependencies>"
	u := mergedOrders(t, pom("orders", "", body))
	wantDeps := []core.DependsOn{{To: "acme/shop/api", Pin: "2.0"}, {To: "acme/shop/client", Pin: "1.0"}}
	if !reflect.DeepEqual(u.DependsOn, wantDeps) {
		t.Fatalf("depends on %+v, want %+v", u.DependsOn, wantDeps)
	}
	if want := []core.UnresolvedUse{{Name: "com.acme:ghost", Pin: "3.0"}}; !reflect.DeepEqual(u.UnresolvedUses, want) {
		t.Fatalf("unresolved uses %+v, want %+v", u.UnresolvedUses, want)
	}
}

func TestRescanOfVersionedDependenciesIsIdentical(t *testing.T) {
	var deps string
	var want []string
	for i := 0; i < 12; i++ {
		name, ver := "lib"+string(rune('a'+i)), "1."+string(rune('a'+i))
		deps += depVersioned("org.third", name, ver)
		want = append(want, "org.third:"+name+"@"+ver)
	}
	p := pom("orders", "", "<dependencies>"+deps+"</dependencies>")
	first := scanned(t, "acme/orders", map[string]string{"pom.xml": p})
	var got []string
	for _, d := range first[0].Dependencies {
		got = append(got, d.Name+"@"+d.Pin)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("dependencies %v, want %v in declaration order", got, want)
	}
	for i := 0; i < 20; i++ {
		if again := scanned(t, "acme/orders", map[string]string{"pom.xml": p}); !reflect.DeepEqual(first, again) {
			t.Fatalf("scans differ:\n%+v\n%+v", first, again)
		}
	}
}

// childPom is a module that inherits from parent (group com.acme) and declares each dependency with the given body.
func childPom(artifact, parentArtifact, body string) string {
	return `<project><parent><groupId>com.acme</groupId><artifactId>` + parentArtifact + `</artifactId><version>1</version></parent>` +
		`<artifactId>` + artifact + `</artifactId>` + body + `</project>`
}

func managedParent(artifact, managed, props string) string {
	return pom(artifact, "pom", "<properties>"+props+"</properties><dependencyManagement><dependencies>"+managed+"</dependencies></dependencyManagement>")
}

func unversioned(group, artifact string) string {
	return "<dependencies><dependency><groupId>" + group + "</groupId><artifactId>" + artifact + "</artifactId></dependency></dependencies>"
}

func mergeAll(t *testing.T, repos ...map[string]map[string]string) map[domain.UnitKey]core.MapUnit {
	t.Helper()
	var facts []domain.UnitFact
	for _, r := range repos {
		for name, tree := range r {
			facts = append(facts, scanned(t, domain.RepositoryName(name), tree)...)
		}
	}
	out := map[domain.UnitKey]core.MapUnit{}
	for _, u := range core.MergeFacts(facts, core.Classifier{Prefixes: []string{"com.acme"}}) {
		out[u.Key] = u
	}
	return out
}

func TestPinManagedByParentInAnotherRepositoryResolves(t *testing.T) {
	parent := map[string]map[string]string{"acme/platform": {"pom.xml": managedParent("platform-parent", depVersioned("org.third", "lib", "${lib.version}"), "<lib.version>4.5</lib.version>")}}
	child := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", unversioned("org.third", "lib"))}}
	want := []core.ExternalLibrary{{Name: "org.third:lib", Pin: "4.5"}}
	for name, order := range map[string][]map[string]map[string]string{"parent first": {parent, child}, "child first": {child, parent}} {
		if got := mergeAll(t, order...)["acme/orders"].ExternalLibraries; !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: external libraries %+v, want %+v", name, got, want)
		}
	}
}

func TestPinInheritedFromParentOutsideTheWorkspaceIsUnresolved(t *testing.T) {
	child := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", unversioned("org.third", "lib"))}}
	want := []core.ExternalLibrary{{Name: "org.third:lib", PinUnresolved: true}}
	if got := mergeAll(t, child)["acme/orders"].ExternalLibraries; !reflect.DeepEqual(got, want) {
		t.Fatalf("external libraries %+v, want %+v", got, want)
	}
}

func TestPinFromUnmanagedDependencyInWorkspaceParentIsUnresolved(t *testing.T) {
	parent := map[string]map[string]string{"acme/platform": {"pom.xml": managedParent("platform-parent", depVersioned("org.third", "other", "1.0"), "")}}
	child := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", unversioned("org.third", "lib"))}}
	want := []core.ExternalLibrary{{Name: "org.third:lib", PinUnresolved: true}}
	if got := mergeAll(t, parent, child)["acme/orders"].ExternalLibraries; !reflect.DeepEqual(got, want) {
		t.Fatalf("external libraries %+v, want %+v", got, want)
	}
}

func TestPinResolvesThroughGrandparentAcrossRepositories(t *testing.T) {
	grand := map[string]map[string]string{"acme/base": {"pom.xml": managedParent("base-parent", depVersioned("org.third", "lib", "${v}"), "<v>7</v>")}}
	mid := map[string]map[string]string{"acme/platform": {"pom.xml": childPom("platform-parent", "base-parent", "<packaging>pom</packaging>")}}
	child := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", unversioned("org.third", "lib"))}}
	want := []core.ExternalLibrary{{Name: "org.third:lib", Pin: "7"}}
	if got := mergeAll(t, child, mid, grand)["acme/orders"].ExternalLibraries; !reflect.DeepEqual(got, want) {
		t.Fatalf("external libraries %+v, want %+v", got, want)
	}
}

func bomImport(artifact string) string {
	return "<dependency><groupId>com.acme</groupId><artifactId>" + artifact + "</artifactId><version>1</version><type>pom</type><scope>import</scope></dependency>"
}

func TestBillOfMaterialsOutsideTheWorkspaceLeavesVersionsUnresolved(t *testing.T) {
	parent := map[string]map[string]string{"acme/platform": {"pom.xml": managedParent("platform-parent", bomImport("external-bom"), "")}}
	child := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", unversioned("org.third", "lib"))}}
	want := []core.ExternalLibrary{{Name: "org.third:lib", PinUnresolved: true}}
	if got := mergeAll(t, parent, child)["acme/orders"].ExternalLibraries; !reflect.DeepEqual(got, want) {
		t.Fatalf("external libraries %+v, want %+v", got, want)
	}
}

func TestBillOfMaterialsInTheWorkspaceResolves(t *testing.T) {
	bom := map[string]map[string]string{"acme/bom": {"pom.xml": managedParent("shared-bom", depVersioned("org.third", "lib", "2.2"), "")}}
	parent := map[string]map[string]string{"acme/platform": {"pom.xml": managedParent("platform-parent", bomImport("shared-bom"), "")}}
	child := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", unversioned("org.third", "lib"))}}
	want := []core.ExternalLibrary{{Name: "org.third:lib", Pin: "2.2"}}
	if got := mergeAll(t, child, bom, parent)["acme/orders"].ExternalLibraries; !reflect.DeepEqual(got, want) {
		t.Fatalf("external libraries %+v, want %+v", got, want)
	}
}

func TestChildPropertyOverridesInheritedPlaceholder(t *testing.T) {
	parent := map[string]map[string]string{"acme/platform": {"pom.xml": managedParent("platform-parent", depVersioned("org.third", "lib", "${lib.version}"), "<lib.version>1</lib.version>")}}
	child := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", "<properties><lib.version>9</lib.version></properties>"+unversioned("org.third", "lib"))}}
	want := []core.ExternalLibrary{{Name: "org.third:lib", Pin: "9"}}
	if got := mergeAll(t, parent, child)["acme/orders"].ExternalLibraries; !reflect.DeepEqual(got, want) {
		t.Fatalf("external libraries %+v, want %+v", got, want)
	}
}

func TestInheritedPlaceholderWithNoValueIsUnresolved(t *testing.T) {
	parent := map[string]map[string]string{"acme/platform": {"pom.xml": managedParent("platform-parent", depVersioned("org.third", "lib", "${missing}"), "")}}
	child := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", unversioned("org.third", "lib"))}}
	want := []core.ExternalLibrary{{Name: "org.third:lib", PinUnresolved: true}}
	if got := mergeAll(t, parent, child)["acme/orders"].ExternalLibraries; !reflect.DeepEqual(got, want) {
		t.Fatalf("external libraries %+v, want %+v", got, want)
	}
}

func TestPropertyInheritedFromParentInAnotherRepositoryResolves(t *testing.T) {
	parent := map[string]map[string]string{"acme/platform": {"pom.xml": pom("platform-parent", "pom", "<properties><lib.version>3.1</lib.version></properties>")}}
	child := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", "<dependencies>"+depVersioned("org.third", "lib", "${lib.version}")+"</dependencies>")}}
	want := []core.ExternalLibrary{{Name: "org.third:lib", Pin: "3.1"}}
	for name, order := range map[string][]map[string]map[string]string{"parent first": {parent, child}, "child first": {child, parent}} {
		if got := mergeAll(t, order...)["acme/orders"].ExternalLibraries; !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: external libraries %+v, want %+v", name, got, want)
		}
	}
	// the parent is outside the Workspace: the property is unknown, so the Pin is unresolved
	if got := mergeAll(t, child)["acme/orders"].ExternalLibraries; !reflect.DeepEqual(got, []core.ExternalLibrary{{Name: "org.third:lib", PinUnresolved: true}}) {
		t.Fatalf("external libraries %+v, want an unresolved Pin", got)
	}
}

func TestInternalDependencyInheritsItsPinFromTheParent(t *testing.T) {
	shop := map[string]map[string]string{"acme/shop": shopTree}
	parent := map[string]map[string]string{"acme/platform": {"pom.xml": managedParent("platform-parent", depVersioned("com.acme", "shop-client", "${shop.version}")+depVersioned("com.acme", "ghost", "${shop.version}"), "<shop.version>1.5</shop.version>")}}
	orders := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", "<dependencies>"+
		"<dependency><groupId>com.acme</groupId><artifactId>shop-client</artifactId></dependency>"+
		"<dependency><groupId>com.acme</groupId><artifactId>ghost</artifactId></dependency></dependencies>")}}
	got := mergeAll(t, shop, parent, orders)["acme/orders"]
	if want := []core.DependsOn{{To: "acme/shop/client", Pin: "1.5"}}; !reflect.DeepEqual(got.DependsOn, want) {
		t.Fatalf("depends on %+v, want %+v", got.DependsOn, want)
	}
	if want := []core.UnresolvedUse{{Name: "com.acme:ghost", Pin: "1.5"}}; !reflect.DeepEqual(got.UnresolvedUses, want) {
		t.Fatalf("unresolved uses %+v, want %+v", got.UnresolvedUses, want)
	}
	// the parent is outside the Workspace: both Pins are marked unresolved and carry no value
	got = mergeAll(t, shop, orders)["acme/orders"]
	if want := []core.DependsOn{{To: "acme/shop/client", PinUnresolved: true}}; !reflect.DeepEqual(got.DependsOn, want) {
		t.Fatalf("depends on %+v, want %+v", got.DependsOn, want)
	}
	if want := []core.UnresolvedUse{{Name: "com.acme:ghost", PinUnresolved: true}}; !reflect.DeepEqual(got.UnresolvedUses, want) {
		t.Fatalf("unresolved uses %+v, want %+v", got.UnresolvedUses, want)
	}
}

func TestParentDefinedInTwoRepositoriesResolvesTheSameInEitherScanOrder(t *testing.T) {
	first := map[string]map[string]string{"acme/a-platform": {"pom.xml": managedParent("platform-parent", depVersioned("org.third", "lib", "1"), "")}}
	second := map[string]map[string]string{"acme/b-platform": {"pom.xml": managedParent("platform-parent", depVersioned("org.third", "lib", "2"), "")}}
	child := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", unversioned("org.third", "lib"))}}
	want := []core.ExternalLibrary{{Name: "org.third:lib", Pin: "1"}} // the lowest Unit key wins
	orders := map[string][]map[string]map[string]string{
		"a b child": {first, second, child}, "b a child": {second, first, child},
		"child a b": {child, first, second}, "child b a": {child, second, first},
		"a child b": {first, child, second}, "b child a": {second, child, first},
	}
	for name, order := range orders {
		if got := mergeAll(t, order...)["acme/orders"].ExternalLibraries; !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: external libraries %+v, want %+v", name, got, want)
		}
	}
}

func TestManagedEntryWithoutGroupTakesThePomsOwnGroup(t *testing.T) {
	for name, group := range map[string]string{"no groupId": "", "project.groupId": "<groupId>${project.groupId}</groupId>"} {
		entry := "<dependency>" + group + "<artifactId>ghost</artifactId><version>6</version></dependency>"
		parent := map[string]map[string]string{"acme/platform": {"pom.xml": managedParent("platform-parent", entry, "")}}
		child := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", unversioned("com.acme", "ghost"))}}
		want := []core.UnresolvedUse{{Name: "com.acme:ghost", Pin: "6"}}
		if got := mergeAll(t, parent, child)["acme/orders"].UnresolvedUses; !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: unresolved uses %+v, want %+v", name, got, want)
		}
	}
}

func importingChild(bom string) map[string]map[string]string {
	body := "<dependencyManagement><dependencies>" + bomImport(bom) + "</dependencies></dependencyManagement>" + unversioned("org.third", "lib")
	return map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", body)}}
}

func TestInheritedManagementWinsOverTheChildsImportedBillOfMaterials(t *testing.T) {
	bom := map[string]map[string]string{"acme/bom": {"pom.xml": managedParent("shared-bom", depVersioned("org.third", "lib", "2"), "")}}
	parent := map[string]map[string]string{"acme/platform": {"pom.xml": managedParent("platform-parent", depVersioned("org.third", "lib", "1"), "")}}
	if got, want := mergeAll(t, bom, parent, importingChild("shared-bom"))["acme/orders"].ExternalLibraries, []core.ExternalLibrary{{Name: "org.third:lib", Pin: "1"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("external libraries %+v, want %+v: the parent's management beats the child's import", got, want)
	}
	// where the parent manages nothing for it, the child's own import still supplies the Pin
	emptyParent := map[string]map[string]string{"acme/platform": {"pom.xml": managedParent("platform-parent", depVersioned("org.third", "other", "5"), "")}}
	if got, want := mergeAll(t, bom, emptyParent, importingChild("shared-bom"))["acme/orders"].ExternalLibraries, []core.ExternalLibrary{{Name: "org.third:lib", Pin: "2"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("external libraries %+v, want %+v", got, want)
	}
	// the child's own entry beats both
	own := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent",
		"<dependencyManagement><dependencies>"+depVersioned("org.third", "lib", "8")+bomImport("shared-bom")+"</dependencies></dependencyManagement>"+unversioned("org.third", "lib"))}}
	if got, want := mergeAll(t, bom, parent, own)["acme/orders"].ExternalLibraries, []core.ExternalLibrary{{Name: "org.third:lib", Pin: "8"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("external libraries %+v, want %+v", got, want)
	}
}

func TestChildPropertyDoesNotOverrideAPlaceholderInsideAnImportedBillOfMaterials(t *testing.T) {
	bom := map[string]map[string]string{"acme/bom": {"pom.xml": managedParent("shared-bom", depVersioned("org.third", "lib", "${lib.version}"), "<lib.version>2</lib.version>")}}
	parent := map[string]map[string]string{"acme/platform": {"pom.xml": pom("platform-parent", "pom", "")}}
	body := "<properties><lib.version>9</lib.version></properties><dependencyManagement><dependencies>" + bomImport("shared-bom") + "</dependencies></dependencyManagement>" + unversioned("org.third", "lib")
	child := map[string]map[string]string{"acme/orders": {"pom.xml": childPom("orders", "platform-parent", body)}}
	if got, want := mergeAll(t, bom, parent, child)["acme/orders"].ExternalLibraries, []core.ExternalLibrary{{Name: "org.third:lib", Pin: "2"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("external libraries %+v, want %+v: the bill of materials resolves its own placeholder", got, want)
	}
	// a placeholder the bill of materials does not define stays unresolved even though the child defines it
	undefined := map[string]map[string]string{"acme/bom": {"pom.xml": managedParent("shared-bom", depVersioned("org.third", "lib", "${lib.version}"), "")}}
	if got, want := mergeAll(t, undefined, parent, child)["acme/orders"].ExternalLibraries, []core.ExternalLibrary{{Name: "org.third:lib", PinUnresolved: true}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("external libraries %+v, want %+v", got, want)
	}
}

func thirdParty(deps ...string) string {
	return "<dependencies>" + strings.Join(deps, "") + "</dependencies>"
}

func declaringModuleTree() map[string]string {
	return map[string]string{
		"pom.xml":      pom("shop-parent", "pom", modules("core", "api", "worker")),
		"core/pom.xml": pom("shop-core", "", thirdParty(depVersioned("org.third", "json", "1.0"), depVersioned("org.third", "log", "3.0"))),
		"api/pom.xml": pom("shop-api", "", thirdParty(
			depVersioned("org.third", "web", "2.0"), depVersioned("org.third", "json", "1.0"), `<dependency><groupId>org.third</groupId><artifactId>meta</artifactId></dependency>`,
			`<dependency><groupId>com.acme</groupId><artifactId>shop-core</artifactId></dependency>`)+bootPlugin),
		"worker/pom.xml": pom("shop-worker", "", thirdParty(depVersioned("org.third", "json", "9.9"))+bootPlugin),
	}
}

func TestExternalLibrariesAttachToTheDeclaringModuleAndRollUpToItsUnit(t *testing.T) {
	units := mergeAll(t, map[string]map[string]string{"acme/shop": declaringModuleTree()})
	want := map[domain.UnitKey][]core.ExternalLibrary{
		"acme/shop/api": {
			{Name: "org.third:json", Pin: "1.0"},
			{Name: "org.third:json", Pin: "1.0", Component: "acme/shop/core"},
			{Name: "org.third:log", Pin: "3.0", Component: "acme/shop/core"},
			{Name: "org.third:meta", PinUnresolved: true},
			{Name: "org.third:web", Pin: "2.0"},
		},
		"acme/shop/worker": {{Name: "org.third:json", Pin: "9.9"}},
	}
	for key, w := range want {
		if got := units[key].ExternalLibraries; !reflect.DeepEqual(got, w) {
			t.Errorf("%s external libraries %+v, want %+v", key, got, w)
		}
	}
}

func TestExternalLibrariesKeepTheirOrderAcrossRescans(t *testing.T) {
	first := mergeAll(t, map[string]map[string]string{"acme/shop": declaringModuleTree()})["acme/shop/api"].ExternalLibraries
	for i := 0; i < 30; i++ {
		if again := mergeAll(t, map[string]map[string]string{"acme/shop": declaringModuleTree()})["acme/shop/api"].ExternalLibraries; !reflect.DeepEqual(first, again) {
			t.Fatalf("rescan %d changed the External libraries:\n%+v\n%+v", i, first, again)
		}
	}
}
