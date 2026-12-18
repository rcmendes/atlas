package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/mapwriter"
)

func bench(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var o, e bytes.Buffer
	code := cli.RunIO(withCommand("benchmark", args), strings.NewReader(""), &o, &e)
	return code, o.String(), e.String()
}

// benchWorkspace writes a Map whose history has REQ-1 (two Repositories, one Component) and REQ-2 (one Repository).
func benchWorkspace(t *testing.T) string {
	ws := t.TempDir()
	req := func(ids ...domain.RequirementID) []domain.RequirementEntry {
		es := []domain.RequirementEntry{}
		for _, id := range ids {
			es = append(es, domain.RequirementEntry{ID: id, Source: domain.CommitSource, Commits: []string{"c"}})
		}
		return es
	}
	units := []core.MapUnit{
		{Key: "acme/orders", Repository: "acme/orders", Requirements: req("REQ-1", "REQ-2"),
			Components: []domain.Component{{Key: "acme/orders:src/pay", Path: "src/pay", Requirements: req("REQ-1")}, {Key: "acme/orders:src/ship", Path: "src/ship"}}},
		{Key: "acme/web", Repository: "acme/web", Requirements: req("REQ-1")},
	}
	if err := mapwriter.Write(ws, nil, units, &mapwriter.History{Source: domain.CommitSource}); err != nil {
		t.Fatal(err)
	}
	mapFolder(t, ws)
	return ws
}

func TestBenchmarkBuildsCasesFromRequirementHistory(t *testing.T) {
	ws := benchWorkspace(t)
	code, out, e := bench(t, "-C", ws, "cases")
	if code != 0 {
		t.Fatal(e)
	}
	var cases []core.BenchmarkCase
	if err := json.Unmarshal([]byte(out), &cases); err != nil || len(cases) != 2 {
		t.Fatal(err, out)
	}
	c := cases[0]
	if c.ID != "REQ-1" || len(c.Repositories) != 2 || len(c.Components) != 1 || c.Components[0] != "acme/orders:src/pay" {
		t.Fatalf("%+v", c)
	}
	if c := cases[1]; c.ID != "REQ-2" || len(c.Repositories) != 1 || len(c.Components) != 0 {
		t.Fatalf("%+v", c)
	}
}

func TestBenchmarkScoresFoundAndWronglyAdded(t *testing.T) {
	ws := benchWorkspace(t)
	ans := filepath.Join(t.TempDir(), "answers.json")
	os.WriteFile(ans, []byte(`{"REQ-1":{"repositories":["acme/orders","acme/billing"],"components":["acme/orders:src/pay","acme/orders:src/ship"]}}`), 0o644)
	code, out, e := bench(t, "-C", ws, "score", "--answers", ans)
	if code != 0 {
		t.Fatal(e)
	}
	var s []core.CaseScore
	if err := json.Unmarshal([]byte(out), &s); err != nil || len(s) != 1 {
		t.Fatal(err, out)
	}
	r, c := s[0].Repositories, s[0].Components
	if len(r.Found) != 1 || r.Missed[0] != "acme/web" || r.Added[0] != "acme/billing" || r.Recall != 0.5 || r.Precise != 0.5 {
		t.Fatalf("%+v", r)
	}
	if len(c.Found) != 1 || len(c.Missed) != 0 || c.Added[0] != "acme/orders:src/ship" || c.Recall != 1 {
		t.Fatalf("%+v", c)
	}
	os.WriteFile(ans, []byte(`{"REQ-9":{}}`), 0o644)
	if code, _, e := bench(t, "-C", ws, "score", "--answers", ans); code == 0 || !strings.Contains(e, "REQ-9") {
		t.Fatal(code, e)
	}
}

func TestBenchmarkHidesScoredRequirementFromHistory(t *testing.T) {
	ws, out := benchWorkspace(t), t.TempDir()
	if code, _, e := bench(t, "-C", ws, "hide", "REQ-1", "--out", out); code != 0 {
		t.Fatal(e)
	}
	raw, _ := os.ReadFile(filepath.Join(out, "map.json"))
	if strings.Contains(string(raw), "REQ-1") || !strings.Contains(string(raw), "REQ-2") {
		t.Fatal(string(raw))
	}
	if orig, _ := os.ReadFile(filepath.Join(ws, "map.json")); !strings.Contains(string(orig), "REQ-1") {
		t.Fatal("source Map changed")
	}
}

// prefixWorkspace writes a Map whose history mixes ID prefixes: PAY-9 and PAY-11 are neighbours of REQ-1.
func prefixWorkspace(t *testing.T) string {
	ws := t.TempDir()
	req := func(ids ...domain.RequirementID) []domain.RequirementEntry {
		es := []domain.RequirementEntry{}
		for _, id := range ids {
			es = append(es, domain.RequirementEntry{ID: id, Source: domain.CommitSource, Commits: []string{"c"}})
		}
		return es
	}
	units := []core.MapUnit{
		{Key: "acme/pay", Repository: "acme/pay", Requirements: req("PAY-9", "PAY-11", "OTHER-1"),
			Components: []domain.Component{{Key: "acme/pay:src", Path: "src", Requirements: req("PAY-9")}}},
		{Key: "acme/req", Repository: "acme/req", Requirements: req("REQ-1")},
	}
	if err := mapwriter.Write(ws, nil, units, &mapwriter.History{Source: domain.CommitSource}); err != nil {
		t.Fatal(err)
	}
	mapFolder(t, ws)
	return ws
}

// mapFolder makes dir a Map folder that commands find with -C: it holds workspace.yaml.
func mapFolder(t *testing.T, dir string) string {
	t.Helper()
	write(t, filepath.Join(dir, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n")
	return dir
}

func hiddenIDs(t *testing.T, ws, out string, args ...string) string {
	t.Helper()
	argv := append([]string{"-C", ws, "hide"}, args...)
	argv = append(argv, "--out", out)
	if code, _, e := bench(t, argv...); code != 0 {
		t.Fatal(e)
	}
	raw, err := os.ReadFile(filepath.Join(out, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestBenchmarkHidesPrefixAndMultipleIDs(t *testing.T) {
	ws, out := prefixWorkspace(t), t.TempDir()
	raw := hiddenIDs(t, ws, out, "REQ-1", "PAY-9", "--prefix", "PAY-")
	for _, leaked := range []string{"REQ-1", "PAY-9", "PAY-11"} {
		if strings.Contains(raw, leaked) {
			t.Fatalf("%s still in hidden Map:\n%s", leaked, raw)
		}
	}
	if !strings.Contains(raw, "OTHER-1") {
		t.Fatal("unrelated Requirement was hidden")
	}
}

func TestBenchmarkHideNeedsASselector(t *testing.T) {
	ws := benchWorkspace(t)
	if code, _, _ := bench(t, "-C", ws, "hide", "--out", t.TempDir()); code == 0 {
		t.Fatal("expected usage error: no ID or prefix")
	}
}

func TestBenchmarkSampleListsIDsOnly(t *testing.T) {
	ws := benchWorkspace(t)
	code, out, e := bench(t, "-C", ws, "sample")
	if code != 0 {
		t.Fatal(e)
	}
	var ids []string
	if err := json.Unmarshal([]byte(out), &ids); err != nil || len(ids) != 2 || ids[0] != "REQ-1" || ids[1] != "REQ-2" {
		t.Fatal(err, out)
	}
	code, out, e = bench(t, "-C", ws, "sample", "--n", "1")
	if code != 0 {
		t.Fatal(e)
	}
	ids = nil
	if err := json.Unmarshal([]byte(out), &ids); err != nil || len(ids) != 1 {
		t.Fatal(err, out)
	}
	// The sample is deterministic: the same n picks the same IDs.
	_, again, _ := bench(t, "-C", ws, "sample", "--n", "1")
	if again != out {
		t.Fatal("sample is not deterministic")
	}
}

func TestBenchmarkNeedsMapAndHistory(t *testing.T) {
	if code, _, e := bench(t, "-C", mapFolder(t, t.TempDir()), "cases"); code == 0 || !strings.Contains(e, "no Map") {
		t.Fatal(code, e)
	}
	if code, _, _ := bench(t); code == 0 {
		t.Fatal("expected usage error")
	}
}
