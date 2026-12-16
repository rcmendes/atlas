package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
