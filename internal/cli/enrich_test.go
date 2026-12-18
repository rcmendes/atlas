package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
)

const goodProfile = `{"purpose":"Stores orders","capabilities":["Place orders"],"concepts":["Order"],"owningTeam":"team-sales","stack":["Rust"],"components":{}}`

func enrich(t *testing.T, ws, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := cli.RunIO(append([]string{"-C", ws, "enrich"}, args...), strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

type pending struct {
	Units []struct {
		Key, Reason string
	}
	DocsDrift []struct {
		Unit    string
		Changed []string
	}
	Glossary []struct{ Term, Definition, Repository string }
}

func pendingOf(t *testing.T, ws string) pending {
	t.Helper()
	code, out, errs := enrich(t, ws, "", "pending")
	var p pending
	if code != 0 || json.Unmarshal([]byte(out), &p) != nil {
		t.Fatal(code, out, errs)
	}
	return p
}

func scanned(t *testing.T) (root, ws string) {
	root, ws, _ = fixture(t)
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	return root, ws
}

func TestPendingListsMissingThenApplyClearsIt(t *testing.T) {
	_, ws := scanned(t)
	if p := pendingOf(t, ws); len(p.Units) != 1 || p.Units[0].Key != "acme/orders" || p.Units[0].Reason != "missing" {
		t.Fatalf("%+v", p)
	}
	if code, _, errs := enrich(t, ws, goodProfile, "apply", "acme/orders"); code != 0 {
		t.Fatal(errs)
	}
	if p := pendingOf(t, ws); len(p.Units) != 0 {
		t.Fatalf("%+v", p)
	}
	page, _ := os.ReadFile(filepath.Join(ws, "units", "acme__orders.md"))
	if !strings.Contains(string(page), "Stores orders") {
		t.Fatal(string(page))
	}
}

func TestEnrichLogsStructuredEvents(t *testing.T) {
	_, ws := scanned(t)
	code, _, errs := enrich(t, ws, "", "pending")
	if code != 0 || !strings.Contains(errs, `msg="enrich pending"`) {
		t.Fatal(code, errs)
	}
	code, _, errs = enrich(t, ws, goodProfile, "apply", "acme/orders")
	if code != 0 {
		t.Fatal(errs)
	}
	for _, want := range []string{`msg="unit profile applied"`, "unit=acme/orders"} {
		if !strings.Contains(errs, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errs)
		}
	}
}

func TestApplyRejectsInvalidInput(t *testing.T) {
	_, ws := scanned(t)
	for name, in := range map[string]string{
		"not json":        "nope",
		"unknown field":   `{"purpose":"x","bogus":1}`,
		"missing purpose": `{"capabilities":["a"],"owningTeam":"t","stack":["Go"]}`,
		"no capabilities": `{"purpose":"p","capabilities":[],"owningTeam":"t","stack":["Go"]}`,
		"unknown section": `{"purpose":"p","capabilities":["a"],"owningTeam":"t","stack":["Go"],"components":{"acme/orders/nope":"x"}}`,
	} {
		if code, _, errs := enrich(t, ws, in, "apply", "acme/orders"); code != 1 || errs == "" {
			t.Errorf("%s: %d %q", name, code, errs)
		}
	}
	if code, _, _ := enrich(t, ws, goodProfile, "apply", "acme/ghost"); code != 1 {
		t.Error("unknown unit accepted")
	}
	if p := pendingOf(t, ws); len(p.Units) != 1 {
		t.Fatalf("rejected input was stored: %+v", p)
	}
}

func TestApplyRejectsSecrets(t *testing.T) {
	_, ws := scanned(t)
	bad := strings.Replace(goodProfile, "Stores orders", "Uses password=hunter2hunter2 to connect", 1)
	code, _, errs := enrich(t, ws, bad, "apply", "acme/orders")
	if code != 1 || !strings.Contains(errs, "secret") {
		t.Fatal(code, errs)
	}
}

func TestProfileCarriesForwardAndGoesStaleOnlyWhenFactsChange(t *testing.T) {
	root, ws := scanned(t)
	enrich(t, ws, goodProfile, "apply", "acme/orders")
	repo := filepath.Join(root, "orders")

	// A source edit leaves the Extracted facts alone: still fresh and carried forward.
	write(t, filepath.Join(repo, "src/lib.rs"), "fn main() {}\n")
	commit(t, repo)
	atlas(root, ws)
	if p := pendingOf(t, ws); len(p.Units) != 0 {
		t.Fatalf("source edit staled the profile: %+v", p)
	}

	// A new dependency changes the Extracted facts: stale, flagged in the index.
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n[dependencies]\nserde = \"1\"\n")
	commit(t, repo)
	atlas(root, ws)
	if p := pendingOf(t, ws); len(p.Units) != 1 || p.Units[0].Reason != "stale" {
		t.Fatalf("%+v", p)
	}
	idx, _ := os.ReadFile(filepath.Join(ws, "INDEX.md"))
	if !strings.Contains(string(idx), "stale unit profile") {
		t.Fatal(string(idx))
	}
	// Staleness is sticky across scans until the profile is rewritten.
	atlas(root, ws)
	if p := pendingOf(t, ws); len(p.Units) != 1 {
		t.Fatalf("%+v", p)
	}
	enrich(t, ws, goodProfile, "apply", "acme/orders")
	if p := pendingOf(t, ws); len(p.Units) != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestDescriptorProfileIsNeverOverwrittenOrPending(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, ".atlas.yaml"), "units:\n  - path: \"\"\n    profile:\n      purpose: Stated by people\n      capabilities: [Place orders]\n      owning_team: team-sales\n      stack: [Rust]\n")
	commit(t, repo)
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	if p := pendingOf(t, ws); len(p.Units) != 0 {
		t.Fatalf("%+v", p)
	}
	if code, _, errs := enrich(t, ws, goodProfile, "apply", "acme/orders"); code != 1 || !strings.Contains(errs, "Descriptor") {
		t.Fatal(code, errs)
	}
	// An invalid Descriptor profile fails the scan.
	write(t, filepath.Join(repo, ".atlas.yaml"), "units:\n  - path: \"\"\n    profile:\n      purpose: \"\"\n")
	commit(t, repo)
	if code, _ := atlas(root, ws); code != 1 {
		t.Fatal("invalid Descriptor profile accepted")
	}
}

func TestPendingIncludesKnowledgeGlossary(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, ".atlas.yaml"), "knowledge: true\n")
	write(t, filepath.Join(repo, "GLOSSARY.md"), "**Order**:\nA customer purchase.\n")
	commit(t, repo)
	atlas(root, ws)
	p := pendingOf(t, ws)
	if len(p.Glossary) != 1 || p.Glossary[0].Term != "Order" || p.Glossary[0].Definition != "A customer purchase." {
		t.Fatalf("%+v", p)
	}
}

func TestEnrichNeedsAMap(t *testing.T) {
	if code, _, errs := enrich(t, mapFolder(t, t.TempDir()), "", "pending"); code != 1 || !strings.Contains(errs, "atlas scan") {
		t.Fatal(code, errs)
	}
}

func TestWorkspaceYamlFlagsKnowledgeRepository(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "GLOSSARY.md"), "**Order**:\nA customer purchase.\n")
	commit(t, repo)
	// Without the flag the glossary is ignored.
	atlas(root, ws)
	if p := pendingOf(t, ws); len(p.Glossary) != 0 {
		t.Fatalf("%+v", p)
	}
	// A Descriptor flag and the workspace.yaml entry agree harmlessly.
	write(t, filepath.Join(ws, "workspace.yaml"), cli.WorkspaceProfile{Core: []string{"git@github.com:acme/orders.git"}, Knowledge: []string{"git@github.com:acme/orders.git"}}.YAML())
	write(t, filepath.Join(repo, ".atlas.yaml"), "knowledge: true\n")
	commit(t, repo)
	for _, both := range []bool{true, false} {
		if !both {
			os.Remove(filepath.Join(repo, ".atlas.yaml"))
			commit(t, repo)
		}
		atlas(root, ws)
		if p := pendingOf(t, ws); len(p.Glossary) != 1 || p.Glossary[0].Term != "Order" {
			t.Fatalf("both=%v %+v", both, p)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	if !strings.Contains(string(raw), `"knowledge": true`) && !strings.Contains(string(raw), `"knowledge":true`) {
		t.Fatal(string(raw))
	}
}

func TestPendingAllAndUnitListUpToDateProfiles(t *testing.T) {
	_, ws := scanned(t)
	enrich(t, ws, goodProfile, "apply", "acme/orders")
	for _, args := range [][]string{{"pending", "--all"}, {"pending", "--unit", "acme/orders"}} {
		code, out, errs := enrich(t, ws, "", args...)
		var p pending
		if code != 0 || json.Unmarshal([]byte(out), &p) != nil || len(p.Units) != 1 || p.Units[0].Reason != "requested" {
			t.Fatal(args, code, out, errs)
		}
	}
	if code, _, errs := enrich(t, ws, "", "pending", "--unit", "nope"); code != 1 || !strings.Contains(errs, "unknown unit") {
		t.Fatal(code, errs)
	}
}

func TestPendingAllSkipsDescriptorProfiles(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, ".atlas.yaml"), "units:\n  - path: \"\"\n    profile:\n      purpose: Stated by people\n      capabilities: [Place orders]\n      owning_team: team-sales\n      stack: [Rust]\n")
	commit(t, repo)
	atlas(root, ws)
	for _, args := range [][]string{{"pending", "--all"}, {"pending", "--unit", "acme/orders"}} {
		code, out, errs := enrich(t, ws, "", args...)
		var p pending
		if code != 0 || json.Unmarshal([]byte(out), &p) != nil || len(p.Units) != 0 {
			t.Fatal(args, code, out, errs)
		}
	}
}

func TestGlossaryChangeMakesProfilesStale(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, ".atlas.yaml"), "knowledge: true\n")
	write(t, filepath.Join(repo, "GLOSSARY.md"), "**Order**:\nA customer purchase.\n")
	commit(t, repo)
	atlas(root, ws)
	if code, _, errs := enrich(t, ws, goodProfile, "apply", "acme/orders"); code != 0 {
		t.Fatal(errs)
	}
	atlas(root, ws)
	if p := pendingOf(t, ws); len(p.Units) != 0 {
		t.Fatalf("unchanged glossary must not make a profile stale: %+v", p)
	}
	write(t, filepath.Join(repo, "GLOSSARY.md"), "**Order**:\nA customer purchase, paid or not.\n")
	commit(t, repo)
	atlas(root, ws)
	if p := pendingOf(t, ws); len(p.Units) != 1 || p.Units[0].Reason != "glossary changed" {
		t.Fatalf("%+v", p)
	}
	// Rewriting the profile clears it.
	if code, _, errs := enrich(t, ws, goodProfile, "apply", "acme/orders"); code != 0 {
		t.Fatal(errs)
	}
	atlas(root, ws)
	if p := pendingOf(t, ws); len(p.Units) != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestPendingExplainsEmptyAndPendingOnStderr(t *testing.T) {
	_, ws := scanned(t)
	_, _, errs := enrich(t, ws, "", "pending")
	if !strings.Contains(errs, "1 of 1 Units pending (1 missing, 0 stale, 0 requested)") {
		t.Fatal(errs)
	}
	enrich(t, ws, goodProfile, "apply", "acme/orders")
	code, out, errs := enrich(t, ws, "", "pending")
	if code != 0 || !strings.Contains(errs, "0 of 1 Units pending") || !strings.Contains(errs, "all profiles current; --all or --unit <key> rewrites them") {
		t.Fatal(code, errs)
	}
	if strings.Contains(out, "all profiles current") {
		t.Fatal("summary leaked to stdout:", out)
	}
	_, _, errs = enrich(t, ws, "", "pending", "--all")
	if !strings.Contains(errs, "1 of 1 Units pending (0 missing, 0 stale, 1 requested)") {
		t.Fatal(errs)
	}
}

func TestDocsDriftIsAHintAndNeverMakesProfilesStale(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "README.md"), "v1\n")
	commit(t, repo)
	atlas(root, ws)
	if code, _, errs := enrich(t, ws, goodProfile, "apply", "acme/orders"); code != 0 {
		t.Fatal(errs)
	}
	atlas(root, ws)
	if p := pendingOf(t, ws); len(p.Units) != 0 || len(p.DocsDrift) != 0 {
		t.Fatalf("unchanged docs: %+v", p)
	}
	write(t, filepath.Join(repo, "README.md"), "v2\n")
	commit(t, repo)
	atlas(root, ws)
	p := pendingOf(t, ws)
	if len(p.Units) != 0 {
		t.Fatalf("docs drift must not make the profile pending or stale: %+v", p)
	}
	if len(p.DocsDrift) != 1 || p.DocsDrift[0].Unit != "acme/orders" || len(p.DocsDrift[0].Changed) != 1 || p.DocsDrift[0].Changed[0] != "README.md" {
		t.Fatalf("%+v", p)
	}
	// Rewriting the profile records the new hashes and clears the hint.
	if code, _, errs := enrich(t, ws, goodProfile, "apply", "acme/orders"); code != 0 {
		t.Fatal(errs)
	}
	if p := pendingOf(t, ws); len(p.DocsDrift) != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestProfileWithoutDocHashesGivesNoDriftHint(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "README.md"), "v1\n")
	commit(t, repo)
	atlas(root, ws)
	if code, _, errs := enrich(t, ws, goodProfile, "apply", "acme/orders"); code != 0 {
		t.Fatal(errs)
	}
	// Simulate a profile stored before this change: no docHashes on it.
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, u := range m["units"].([]any) {
		delete(u.(map[string]any)["profile"].(map[string]any), "docHashes")
	}
	raw, _ = json.Marshal(m)
	write(t, filepath.Join(ws, "map.json"), string(raw))
	write(t, filepath.Join(repo, "README.md"), "v2\n")
	commit(t, repo)
	atlas(root, ws)
	if p := pendingOf(t, ws); len(p.Units) != 0 || len(p.DocsDrift) != 0 {
		t.Fatalf("%+v", p)
	}
}
