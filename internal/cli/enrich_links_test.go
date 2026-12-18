package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const linkedSpec = "openapi: 3.0.0\ninfo:\n  title: Orders API\npaths:\n  /orders:\n    get: {}\n"

const linkedProfile = `{"purpose":"Stores orders","capabilities":["Place orders"],"owningTeam":"team-sales","stack":["Rust"],"components":{}}`

func linkedWS(t *testing.T) (root, ws, repo string) {
	t.Helper()
	root, ws = t.TempDir(), t.TempDir()
	repo = filepath.Join(root, "orders")
	runGit(t, root, "init", "-q", "-b", "main", repo)
	os.WriteFile(filepath.Join(repo, "Cargo.toml"), []byte("[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n"), 0o644)
	commitAll(t, repo, "init")
	runGit(t, repo, "remote", "add", "origin", "https://github.com/acme/orders.git")
	writeWS(t, ws, "")
	return
}

func writeWS(t *testing.T, ws, requirements string) {
	t.Helper()
	y := "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\nenrichment:\n  provider: anthropic\n  model: some-model\n" + requirements
	os.WriteFile(filepath.Join(ws, "workspace.yaml"), []byte(y), 0o644)
}

func commitAll(t *testing.T, repo, msg string) {
	t.Helper()
	runGit(t, repo, "add", ".")
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", msg)
}

func scanLinkedWS(t *testing.T, root, ws string) {
	t.Helper()
	if code := Run([]string{"-C", ws, "scan", "--root", root}, &bytes.Buffer{}); code != 0 {
		t.Fatal("scan failed")
	}
}

func pendingText(t *testing.T, ws string, args ...string) string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := RunIO(append([]string{"-C", ws, "enrich", "pending"}, args...), strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	return out.String()
}

func TestEnrichInputCarriesEntryPointKindAndNameButNoLinks(t *testing.T) {
	root, ws, repo := linkedWS(t)
	os.WriteFile(filepath.Join(repo, "openapi.yaml"), []byte(linkedSpec), 0o644)
	commitAll(t, repo, "api")
	writeWS(t, ws, "requirements:\n  pattern: '[A-Z]+-\\d+'\n  url: https://tracker.example/browse/{id}\n")
	scanLinkedWS(t, root, ws)
	if m, _ := os.ReadFile(filepath.Join(ws, "map.json")); !strings.Contains(string(m), "github.com/acme/orders/blob/") {
		t.Fatal("fixture has no links in the Map")
	}
	f := &fakeProvider{reply: linkedProfile}
	withProvider(t, f)
	if code, _, errs := runEnrich(t, ws); code != 0 || len(f.seen) != 1 {
		t.Fatal(code, errs, f.seen)
	}
	for name, got := range map[string]string{"pending": pendingText(t, ws, "--all"), "run": f.seen[0]} {
		if !strings.Contains(got, "GET /orders") {
			t.Errorf("%s: Entry point name missing:\n%s", name, got)
		}
		for _, banned := range []string{"github.com", "https://", "webBase", `"url"`, `"line"`, "tracker.example"} {
			if strings.Contains(got, banned) {
				t.Errorf("%s: input contains %q:\n%s", name, banned, got)
			}
		}
	}
}

func TestLinksNeverStaleAProfileButNewContractEntryPointsDoOnce(t *testing.T) {
	root, ws, repo := linkedWS(t)
	scanLinkedWS(t, root, ws)
	withProvider(t, &fakeProvider{reply: linkedProfile})
	if code, _, errs := runEnrich(t, ws); code != 0 {
		t.Fatal(errs)
	}
	fresh := func(when string) {
		t.Helper()
		if p := pendingText(t, ws); strings.Contains(p, `"reason"`) {
			t.Fatalf("%s: a Unit is pending:\n%s", when, p)
		}
	}
	fresh("before contracts")

	// The first scan with contract Entry points marks the Unit stale, once.
	os.WriteFile(filepath.Join(repo, "openapi.yaml"), []byte(linkedSpec), 0o644)
	commitAll(t, repo, "api")
	scanLinkedWS(t, root, ws)
	if p := pendingText(t, ws); !strings.Contains(p, `"reason": "stale"`) {
		t.Fatalf("Unit not stale after gaining Entry points:\n%s", p)
	}
	if code, _, errs := runEnrich(t, ws); code != 0 {
		t.Fatal(errs)
	}
	scanLinkedWS(t, root, ws)
	fresh("after rewrite")

	// A new SHA, a moved line and a changed requirements.url leave the profile fresh.
	os.WriteFile(filepath.Join(repo, "openapi.yaml"), []byte("# moved\n"+linkedSpec), 0o644)
	commitAll(t, repo, "shift lines")
	writeWS(t, ws, "requirements:\n  url: https://tracker.example/browse/{id}\n")
	scanLinkedWS(t, root, ws)
	fresh("after line, SHA and template change")
}
