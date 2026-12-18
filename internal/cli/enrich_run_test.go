package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/config"
	"github.com/rcmendes/atlas/internal/ports"
)

type fakeProvider struct {
	reply string
	err   error
	seen  []string
}

func (f *fakeProvider) Profile(_ context.Context, in []byte) ([]byte, error) {
	f.seen = append(f.seen, string(in))
	return []byte(f.reply), f.err
}

func withProvider(t *testing.T, p ports.ProfileProvider) {
	old := newProvider
	newProvider = func(config.Enrichment) (ports.ProfileProvider, error) { return p, nil }
	t.Cleanup(func() { newProvider = old })
}

func runEnrich(t *testing.T, ws string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := RunIO([]string{"-C", ws, "enrich"}, strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

func scannedWS(t *testing.T) string {
	t.Helper()
	ws, _ := scannedWSWithRoot(t)
	return ws
}

// scannedWSWithRoot is scannedWS that also returns the folder of clones, for a test that scans again.
func scannedWSWithRoot(t *testing.T) (ws, root string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	root, ws = t.TempDir(), t.TempDir()
	repo := filepath.Join(root, "orders")
	for _, c := range [][]string{{"init", "-q", "-b", "main", repo}} {
		runGit(t, root, c...)
	}
	os.WriteFile(filepath.Join(repo, "Cargo.toml"), []byte("[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n"), 0o644)
	runGit(t, repo, "add", ".")
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "init")
	os.WriteFile(filepath.Join(ws, "workspace.yaml"), []byte("profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\nenrichment:\n  provider: anthropic\n  model: some-model\n"), 0o644)
	if code := Run([]string{"-C", ws, "scan", "--root", root}, &bytes.Buffer{}); code != 0 {
		t.Fatal("scan failed")
	}
	return ws, root
}

func TestEnrichRunWritesOnlyMissingAndStaleProfiles(t *testing.T) {
	ws := scannedWS(t)
	f := &fakeProvider{reply: `{"purpose":"Stores orders","capabilities":["Place orders"],"owningTeam":"team-sales","stack":["Rust"],"components":{}}`}
	withProvider(t, f)
	code, out, errs := runEnrich(t, ws)
	if code != 0 || !strings.Contains(out, "enriched acme/orders") || len(f.seen) != 1 {
		t.Fatal(code, out, errs, f.seen)
	}
	page, _ := os.ReadFile(filepath.Join(ws, "units", "acme__orders.md"))
	if !strings.Contains(string(page), "Stores orders") {
		t.Fatal(string(page))
	}
	// Nothing is missing or stale now: the provider is not called again.
	if code, _, errs := runEnrich(t, ws); code != 0 || len(f.seen) != 1 {
		t.Fatal(code, errs, f.seen)
	}
}

func TestEnrichRunPrintsThePendingSummaryEvenWithoutAProvider(t *testing.T) {
	ws := scannedWS(t)
	old := newProvider
	newProvider = func(config.Enrichment) (ports.ProfileProvider, error) {
		return nil, errors.New("no provider configured")
	}
	t.Cleanup(func() { newProvider = old })
	code, _, errs := runEnrich(t, ws)
	if code == 0 || !strings.Contains(errs, "1 of 1 Units pending (1 missing, 0 stale, 0 requested)") || !strings.Contains(errs, "no provider configured") {
		t.Fatalf("exit %d, want the summary then the provider error:\n%s", code, errs)
	}
}

func TestEnrichRunLogsStructuredEvents(t *testing.T) {
	ws := scannedWS(t)
	f := &fakeProvider{reply: `{"purpose":"Stores orders","capabilities":["Place orders"],"owningTeam":"team-sales","stack":["Rust"],"components":{}}`}
	withProvider(t, f)
	code, out, errs := runEnrich(t, ws)
	if code != 0 {
		t.Fatal(out, errs)
	}
	for _, want := range []string{`msg="enrich run started"`, `msg="unit enriched"`, `msg="enrich run finished"`} {
		if !strings.Contains(errs, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errs)
		}
	}
}

func TestEnrichRunAppliesSchemaAndSecretChecks(t *testing.T) {
	ws := scannedWS(t)
	for name, reply := range map[string]string{
		"secret":  `{"purpose":"Uses password=hunter2hunter2 to connect","capabilities":["a"],"owningTeam":"t","stack":["Go"],"components":{}}`,
		"schema":  `{"purpose":"x","bogus":1}`,
		"garbage": `nope`,
	} {
		withProvider(t, &fakeProvider{reply: reply})
		// Each failed run keeps its Run journal, so the next one discards it.
		if code, _, errs := runEnrichWith(t, ws, "--fresh"); code != 1 || errs == "" {
			t.Errorf("%s: %d %q", name, code, errs)
		}
	}
	m, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	if strings.Contains(string(m), "hunter2") {
		t.Fatal("rejected profile was stored")
	}
	withProvider(t, &fakeProvider{err: errors.New("boom")})
	if code, _, errs := runEnrichWith(t, ws, "--fresh"); code != 1 || !strings.Contains(errs, "boom") {
		t.Fatal(code, errs)
	}
}

func TestEnrichRunNeedsProviderConfigAndKeyFromEnv(t *testing.T) {
	ws := scannedWS(t)
	t.Setenv("ATLAS_TEST_KEY_UNSET", "")
	if _, err := newProvider(config.Enrichment{Provider: "anthropic", Model: "m", APIKeyEnv: "ATLAS_TEST_KEY_UNSET"}); err == nil || !strings.Contains(err.Error(), "ATLAS_TEST_KEY_UNSET") {
		t.Fatal(err)
	}
	// With no enrichment block, ANTHROPIC_API_KEY alone selects API mode.
	t.Setenv("ANTHROPIC_API_KEY", "")
	if _, err := newProvider(config.Enrichment{}); err == nil || !strings.Contains(err.Error(), "ANTHROPIC_API_KEY") || !strings.Contains(err.Error(), "/atlas-enrich") {
		t.Fatalf("no key: want ANTHROPIC_API_KEY and the Agent-mode alternative named, got %v", err)
	}
	t.Setenv("ANTHROPIC_API_KEY", "k")
	if _, err := newProvider(config.Enrichment{}); err != nil {
		t.Fatalf("ANTHROPIC_API_KEY alone should be enough: %v", err)
	}
	os.WriteFile(filepath.Join(ws, "workspace.yaml"), []byte("profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\nenrichment:\n  provider: nope\n  model: m\n"), 0o644)
	if code, _, errs := runEnrich(t, ws); code != 1 || !strings.Contains(errs, "enrichment.provider") {
		t.Fatal(code, errs)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
}

func TestEnrichRunAllRewritesUpToDateProfiles(t *testing.T) {
	ws := scannedWS(t)
	f := &fakeProvider{reply: `{"purpose":"Stores orders","capabilities":["Place orders"],"owningTeam":"team-sales","stack":["Rust"],"components":{}}`}
	withProvider(t, f)
	runEnrich(t, ws)
	var out, errb bytes.Buffer
	// run stays an alias for workflows already copied into Map repositories.
	code := RunIO([]string{"-C", ws, "enrich", "run", "--all"}, strings.NewReader(""), &out, &errb)
	if code != 0 || len(f.seen) != 2 {
		t.Fatal(code, errb.String(), f.seen)
	}
}

// API-mode Enrichment is a refresh too: in a dedicated Map repository it is one commit, so CI
// only has to push.
func TestEnrichRunCommitsInADedicatedMapRepository(t *testing.T) {
	ws := scannedWS(t)
	runGit(t, ws, "init", "-q", "-b", "main")
	runGit(t, ws, "add", "-A")
	runGit(t, ws, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "scan")
	withProvider(t, &fakeProvider{reply: `{"purpose":"Stores orders","capabilities":["Place orders"],"owningTeam":"team-sales","stack":["Rust"],"components":{}}`})
	code, out, errs := runEnrich(t, ws)
	if code != 0 || !strings.Contains(out, `committed "atlas enrich: refresh Unit profiles"`) {
		t.Fatal(code, out, errs)
	}
	st, _ := exec.Command("git", "-C", ws, "status", "--porcelain").Output()
	if len(st) != 0 {
		t.Errorf("enrich should leave a clean Map repository:\n%s", st)
	}
}
