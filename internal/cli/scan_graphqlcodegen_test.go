package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const codegenFixturePom = `<project>
  <artifactId>web</artifactId>
  <build><plugins><plugin>
    <artifactId>graphql-codegen-maven-plugin</artifactId>
    <configuration>
      <graphqlSchemaPaths>
        <path>${project.basedir}/../orders/src/main/resources/schema.graphqls</path>
        <path>${project.basedir}/billing/schema.graphqls</path>
        <path>https://svcuser:s3cretpass@gateway.example.com/graphql</path>
      </graphqlSchemaPaths>
      <apiKey>topsecretkey</apiKey>
    </configuration>
  </plugin></plugins></build>
</project>`

func TestScanOfGraphQLCodegenFixtureShowsACallWithItsInterfaceAndAnUnresolvedUseAndNoSecrets(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withTerminalStderr(t)
	root, ws := t.TempDir(), t.TempDir()
	summaryClone(t, root, "orders", map[string]string{"Cargo.toml": "[package]\nname = \"orders\"\n", "Dockerfile": "FROM scratch\n",
		"src/main/resources/schema.graphqls": "type Query { a: Int }\n"})
	summaryClone(t, root, "web", map[string]string{"pom.xml": codegenFixturePom, "Dockerfile": "FROM scratch\n"})
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n      - url: git@github.com:acme/web.git\n")
	var errb bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &errb); code != 0 {
		t.Fatalf("scan exit %d:\n%s", code, errb.String())
	}
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Units []struct {
			Key            string
			Calls          []struct{ To, Interface string }
			UnresolvedUses []struct{ Name, Kind string }
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, u := range doc.Units {
		if !strings.HasPrefix(u.Key, "acme/web") {
			continue
		}
		found = true
		if len(u.Calls) != 1 || u.Calls[0].To != "acme/orders" || u.Calls[0].Interface != "src/main/resources/schema.graphqls" {
			t.Errorf("calls = %+v, want one to acme/orders on src/main/resources/schema.graphqls", u.Calls)
		}
		if len(u.UnresolvedUses) != 1 || u.UnresolvedUses[0].Name != "billing/schema.graphqls" || u.UnresolvedUses[0].Kind != "graphql-schema" {
			t.Errorf("unresolvedUses = %+v, want billing/schema.graphqls", u.UnresolvedUses)
		}
	}
	if !found {
		t.Fatalf("no acme/web Unit in the Map:\n%s", raw)
	}
	var md strings.Builder
	filepath.Walk(ws, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(p, ".md") {
			b, _ := os.ReadFile(p)
			md.Write(b)
		}
		return nil
	})
	for _, secret := range []string{"s3cretpass", "svcuser", "gateway.example.com", "topsecretkey"} {
		if strings.Contains(string(raw), secret) || strings.Contains(md.String(), secret) {
			t.Errorf("%q reached the Map", secret)
		}
	}
	if !strings.Contains(md.String(), "GraphQL") {
		t.Errorf("the Markdown Map was not read:\n%s", md.String())
	}
}
