package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
)

func mavenPom(artifact, packaging, body string) string {
	return "<project><groupId>com.acme</groupId><artifactId>" + artifact + "</artifactId><packaging>" + packaging + "</packaging>" + body + "</project>"
}

func TestScanMapsMavenRunningModuleAsServiceUnitWithComponentsAndSkipsHostilePoms(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	boot := "<build><plugins><plugin><artifactId>spring-boot-maven-plugin</artifactId></plugin></plugins></build>"
	dep := "<dependencies><dependency><groupId>com.acme</groupId><artifactId>orders-core</artifactId></dependency></dependencies>"
	write(t, filepath.Join(repo, "pom.xml"), mavenPom("orders-parent", "pom", "<modules><module>core</module><module>api</module><module>evil</module><module>big</module></modules>"))
	write(t, filepath.Join(repo, "core/pom.xml"), mavenPom("orders-core", "jar", ""))
	write(t, filepath.Join(repo, "api/pom.xml"), mavenPom("orders-api", "jar", dep+boot))
	write(t, filepath.Join(repo, "evil/pom.xml"), "<?xml version=\"1.0\"?><!DOCTYPE project [<!ENTITY xxe SYSTEM \"file:///etc/passwd\">]><project><artifactId>&xxe;</artifactId></project>")
	write(t, filepath.Join(repo, "big/pom.xml"), mavenPom("big", "jar", "<!--"+strings.Repeat("x", 2<<20)+"-->"))
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "maven")

	code, out, errOut := scanCLI(root, ws)
	if code != 0 || !strings.Contains(errOut+out, "big/pom.xml") {
		t.Fatalf("exit %d, want success with a warning naming the oversized pom:\n%s%s", code, out, errOut)
	}
	first, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Units []struct {
			Key, Kind  string
			Components []struct{ Key, Path string }
		}
	}
	if err := json.Unmarshal(first, &m); err != nil {
		t.Fatal(err)
	}
	// the fixture Repository already holds a root Cargo.toml Unit; the Maven Units come on top of it
	var u struct {
		Key, Kind  string
		Components []struct{ Key, Path string }
	}
	for _, c := range m.Units {
		if strings.HasPrefix(c.Key, "acme/orders/") {
			u = c
		}
	}
	if u.Key != "acme/orders/api" || u.Kind != "Service" || len(u.Components) != 2 || u.Components[0].Key != "acme/orders/core" {
		t.Fatalf("%+v", u)
	}
	if code, _, _ := scanCLI(root, ws); code != 0 {
		t.Fatal(code)
	}
	second, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Error("two scans of the same SHAs differ")
	}
}

func TestScanPromotedMavenModuleIsNotAlsoAComponentOfItsOldUnit(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	boot := "<build><plugins><plugin><artifactId>spring-boot-maven-plugin</artifactId></plugin></plugins></build>"
	depOn := func(artifact string) string {
		return "<dependencies><dependency><groupId>com.acme</groupId><artifactId>" + artifact + "</artifactId></dependency></dependencies>"
	}
	shop := filepath.Join(root, "shop")
	git(t, root, "init", "-q", "-b", "main", shop)
	addOrigin(t, shop)
	write(t, filepath.Join(shop, "pom.xml"), mavenPom("shop-parent", "pom", "<modules><module>core</module><module>client</module><module>api</module></modules>"))
	write(t, filepath.Join(shop, "core/pom.xml"), mavenPom("shop-core", "jar", ""))
	write(t, filepath.Join(shop, "client/pom.xml"), mavenPom("shop-client", "jar", depOn("shop-core")))
	write(t, filepath.Join(shop, "api/pom.xml"), mavenPom("shop-api", "jar", depOn("shop-core")+boot))
	git(t, shop, "add", ".")
	git(t, shop, "commit", "-q", "-m", "shop")
	orders := filepath.Join(root, "orders")
	git(t, root, "init", "-q", "-b", "main", orders)
	addOrigin(t, orders)
	write(t, filepath.Join(orders, "pom.xml"), mavenPom("orders", "jar", depOn("shop-client")))
	git(t, orders, "add", ".")
	git(t, orders, "commit", "-q", "-m", "orders")
	// a product area named like the promoted module makes the scan infer a Component fact for the old Unit
	hub := filepath.Join(root, "hub")
	git(t, root, "init", "-q", "-b", "main", hub)
	addOrigin(t, hub)
	write(t, filepath.Join(hub, "docs/product/areas/client/spec.md"), "# Client\n")
	git(t, hub, "add", ".")
	git(t, hub, "commit", "-q", "-m", "areas")
	write(t, filepath.Join(ws, "workspace.yaml"), cli.WorkspaceProfile{Core: []string{"git@github.com:acme/shop.git", "git@github.com:acme/orders.git", "git@github.com:acme/hub.git"},
		Knowledge: []string{"git@github.com:acme/hub.git"}}.YAML())

	if code, out, errOut := scanCLI(root, ws); code != 0 {
		t.Fatalf("exit %d:\n%s%s", code, out, errOut)
	}
	var m struct {
		Units []struct {
			Key, Kind  string
			Components []struct{ Key string }
		}
	}
	if err := json.Unmarshal([]byte(readFile(t, ws, "map.json")), &m); err != nil {
		t.Fatal(err)
	}
	kinds := map[string]string{}
	for _, u := range m.Units {
		kinds[u.Key] = u.Kind
		for _, c := range u.Components {
			if c.Key == "acme/shop/client" {
				t.Errorf("%s still lists the promoted module acme/shop/client as a Component: %+v", u.Key, u.Components)
			}
		}
	}
	if kinds["acme/shop/client"] != "Library" || kinds["acme/shop/api"] != "Service" {
		t.Fatalf("units %v, want acme/shop/client a Library and acme/shop/api a Service", kinds)
	}
}

func TestScanRecordsMavenExternalLibrariesPerArtifactOnTheDeclaringUnit(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	repo := filepath.Join(root, "shop")
	git(t, root, "init", "-q", "-b", "main", repo)
	addOrigin(t, repo)
	boot := "<build><plugins><plugin><artifactId>spring-boot-maven-plugin</artifactId></plugin></plugins></build>"
	lib := func(artifact, version string) string {
		v := ""
		if version != "" {
			v = "<version>" + version + "</version>"
		}
		return "<dependency><groupId>org.third</groupId><artifactId>" + artifact + "</artifactId>" + v + "</dependency>"
	}
	write(t, filepath.Join(repo, "pom.xml"), mavenPom("shop-parent", "pom", "<modules><module>api</module><module>worker</module></modules>"))
	write(t, filepath.Join(repo, "api/pom.xml"), mavenPom("shop-api", "jar", "<dependencies>"+lib("web", "2.0")+lib("meta", "")+"</dependencies>"+boot))
	write(t, filepath.Join(repo, "worker/pom.xml"), mavenPom("shop-worker", "jar", "<dependencies>"+lib("web", "5.1")+"</dependencies>"+boot))
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "shop")
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/shop.git"))

	run := func() string {
		if code, out, errOut := scanCLI(root, ws); code != 0 {
			t.Fatalf("exit %d:\n%s%s", code, out, errOut)
		}
		return readFile(t, ws, "map.json")
	}
	first := run()
	var m struct {
		Units []struct {
			Key               string
			ExternalLibraries []struct {
				Name, Pin     string
				PinUnresolved bool
			}
		}
	}
	if err := json.Unmarshal([]byte(first), &m); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, u := range m.Units {
		for _, l := range u.ExternalLibraries {
			pin := l.Pin
			if l.PinUnresolved {
				pin = "unresolved"
			}
			got[u.Key+" "+l.Name] = pin
		}
	}
	want := map[string]string{
		"acme/shop/api org.third:web": "2.0", "acme/shop/api org.third:meta": "unresolved", "acme/shop/worker org.third:web": "5.1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("external libraries %v, want %v", got, want)
	}
	if second := run(); first != second {
		t.Error("a rescan of the unchanged fixture changed map.json")
	}
}
