package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanListsOpenAPIOperationsAsEntryPoints(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "Cargo.toml"), "[workspace]\nmembers = [\"crates/api\"]\n\n[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	write(t, filepath.Join(repo, "crates/api/Cargo.toml"), "[package]\nname = \"orders-http\"\nversion = \"0.1.0\"\n")
	write(t, filepath.Join(repo, "crates/api/openapi.yaml"), "openapi: 3.0.0\ninfo:\n  title: Orders API\npaths:\n  /orders:\n    get: {}\n    post: {}\n  /orders/{id}:\n    get: {}\n")
	write(t, filepath.Join(repo, "bad/openapi.json"), "{ not json: [")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "api")

	code, out, errOut := scanCLI(root, ws)
	if code != 0 || !strings.Contains(errOut+out, "bad/openapi.json") {
		t.Fatalf("exit %d, want a warning naming the malformed file:\n%s%s", code, out, errOut)
	}
	first, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Interfaces  []struct{ Kind, Name string }
			EntryPoints []struct {
				Component, Kind, Name string
				Source                struct {
					Location string
					Line     int
				}
				Interface struct{ Kind, Name string }
			}
		}
	}
	if err := json.Unmarshal(first, &m); err != nil || len(m.Units) != 1 {
		t.Fatal(err, string(first))
	}
	u := m.Units[0]
	if len(u.Interfaces) != 3 || u.Interfaces[2].Kind != "HTTP" || u.Interfaces[2].Name != "Orders API" || len(u.EntryPoints) != 3 {
		t.Fatalf("%+v", u)
	}
	for i, want := range []struct {
		name string
		line int
	}{{"GET /orders", 6}, {"POST /orders", 7}, {"GET /orders/{id}", 9}} {
		e := u.EntryPoints[i]
		if e.Kind != "operation" || e.Name != want.name || e.Source.Line != want.line || e.Source.Location != "crates/api/openapi.yaml" ||
			e.Interface.Kind != "HTTP" || e.Interface.Name != "Orders API" || e.Component != "acme/orders/crates/api" {
			t.Errorf("%d: %+v", i, e)
		}
	}
	if code, _, _ := scanCLI(root, ws); code != 0 {
		t.Fatal(code)
	}
	if second, _ := os.ReadFile(filepath.Join(ws, "map.json")); string(first) != string(second) {
		t.Error("two scans of the same SHAs differ")
	}
}

func TestScanListsProtoMethodsAsEntryPoints(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	write(t, filepath.Join(repo, "orders.proto"), "package orders.v1;\n// rpc Secret(A) returns (A);\nservice S1 { rpc A(X) returns (X); rpc B(X) returns (X); }\nservice S2 { rpc C(X) returns (X); }\n")
	write(t, filepath.Join(repo, "types.proto"), "message X {}\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "proto")
	if code, out, errOut := scanCLI(root, ws); code != 0 {
		t.Fatal(code, out, errOut)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Interfaces  []struct{ Kind, Name string }
			EntryPoints []struct {
				Name      string
				Interface struct{ Kind, Name string }
			}
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 1 {
		t.Fatal(err, string(raw))
	}
	u := m.Units[0]
	grpcs := 0
	for _, i := range u.Interfaces {
		if i.Kind == "gRPC" {
			grpcs++
		}
	}
	if grpcs != 1 || len(u.EntryPoints) != 3 || u.EntryPoints[0].Name != "orders.v1.S1/A" || u.EntryPoints[0].Interface.Kind != "gRPC" || strings.Contains(string(raw), "Secret") {
		t.Fatalf("%d %+v", grpcs, u.EntryPoints)
	}
}

func TestScanDescriptorEntryPointsAndUses(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	write(t, filepath.Join(repo, ".atlas.yaml"), "units:\n  - path: \"\"\n    entry_points:\n      - {name: orders sync, path: cmd/sync.go, line: 12}\n      - {name: orders gc, path: cmd/gc.go}\n    uses: [vendor/pay/openapi.yaml, vendor/pay/pay.proto]\n")
	write(t, filepath.Join(repo, "openapi.yaml"), "openapi: 3.0.0\ninfo:\n  title: Orders API\npaths:\n  /orders:\n    get: {}\n")
	write(t, filepath.Join(repo, "vendor/pay/openapi.yaml"), "openapi: 3.0.0\ninfo:\n  title: Pay API\npaths:\n  /pay:\n    get: {}\n")
	write(t, filepath.Join(repo, "vendor/pay/pay.proto"), "package pay;\nservice P { rpc Charge(X) returns (X); }\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "x")
	git(t, repo, "remote", "set-url", "origin", "https://github.com/acme/orders.git")
	if code, out, errOut := scanCLI(root, ws); code != 0 {
		t.Fatal(code, out, errOut)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Interfaces  []struct{ Kind, Name string }
			EntryPoints []struct {
				Kind, Name, URL string
				Interface       *struct{ Kind, Name string }
				Source          struct{ Location string }
			}
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 1 {
		t.Fatal(err, string(raw))
	}
	u := m.Units[0]
	var cmds, ops int
	for _, e := range u.EntryPoints {
		switch e.Kind {
		case "command":
			cmds++
			if e.Interface != nil || !strings.HasPrefix(e.URL, "https://github.com/acme/orders/blob/") || strings.HasPrefix(e.Source.Location, "vendor") {
				t.Errorf("%+v", e)
			}
		case "operation":
			ops++
			if e.Source.Location != "openapi.yaml" {
				t.Errorf("used contract gave an Entry point: %+v", e)
			}
		}
	}
	if cmds != 2 || ops != 1 || len(u.Interfaces) != 2 || u.Interfaces[1].Name != "Orders API" {
		t.Fatalf("cmds=%d ops=%d %+v", cmds, ops, u)
	}
	if !strings.Contains(string(raw), "vendor/pay/pay.proto") {
		t.Error("used contract is not recorded as a use")
	}
}

func TestScanListsGraphQLRootFieldsAndNeverDescriptions(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	write(t, filepath.Join(repo, "schema.graphql"), "# SECRETCOMMENT\ntype Query {\n  \"SECRETDESC\"\n  order: Int\n  orders: Int\n}\ntype Mutation { createOrder: Int }\ntype Subscription { placed: Int }\nextend type Query { me: Int }\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "gql")
	if code, out, errOut := scanCLI(root, ws); code != 0 {
		t.Fatalf("exit %d: %s%s", code, out, errOut)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	if strings.Contains(string(raw), "SECRET") {
		t.Error("description or comment reached the Map")
	}
	var m struct {
		Units []struct {
			Interfaces  []struct{ Kind, Name string }
			EntryPoints []struct {
				Name      string
				Interface struct{ Kind, Name string }
			}
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 1 {
		t.Fatal(err, string(raw))
	}
	var names []string
	for _, e := range m.Units[0].EntryPoints {
		if e.Interface.Kind != "GraphQL" {
			t.Errorf("%+v", e)
		}
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != "Query.order,Query.orders,Mutation.createOrder,Subscription.placed,Query.me" {
		t.Fatalf("%v", names)
	}
}
