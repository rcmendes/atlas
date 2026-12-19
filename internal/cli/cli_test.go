package cli_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/cli"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// profileYAML renders workspace.yaml's `default` Workspace profile (see profileyaml_test.go).
var profileYAML = cli.ProfileYAML

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixture builds a clone of acme/orders under a root and a Workspace folder; it returns the commit SHA.
func fixture(t *testing.T) (root, ws, sha string) {
	root, ws = t.TempDir(), t.TempDir()
	repo := filepath.Join(root, "orders")
	git(t, root, "init", "-q", "-b", "main", repo)
	addOrigin(t, repo)
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\nversion = \"0.1.0\"\n")
	write(t, filepath.Join(repo, "src/lib.rs"), "")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git"))
	return root, ws, git(t, repo, "rev-parse", "HEAD")
}

func atlas(root, ws string) (int, string) {
	var errb bytes.Buffer
	code := cli.Run([]string{"-C", ws, "scan", "--root", root}, &errb)
	return code, errb.String()
}

// cleanRun reports whether stderr holds no warnings or errors; INFO log events are expected.
func cleanRun(errOut string) bool {
	return !strings.Contains(errOut, "level=WARN") && !strings.Contains(errOut, "level=ERROR")
}

func TestScanWritesMapWithStampedExtractedFacts(t *testing.T) {
	root, ws, sha := fixture(t)
	if code, err := atlas(root, ws); code != 0 || !cleanRun(err) {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key, DisplayName, Kind string
			Facts                  []struct {
				Provenance string
				Source     struct{ Repository, SHA string }
			}
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 1 {
		t.Fatal(err, string(raw))
	}
	u := m.Units[0]
	if u.Key != "acme/orders" || u.DisplayName != "orders-api" || u.Kind != "Library" {
		t.Fatalf("%+v", u)
	}
	if f := u.Facts[0]; f.Provenance != "Extracted" || f.Source.Repository != "acme/orders" || f.Source.SHA != sha {
		t.Fatalf("%+v", f)
	}
	idx, _ := os.ReadFile(filepath.Join(ws, "INDEX.md"))
	page, err := os.ReadFile(filepath.Join(ws, "units", "acme__orders.md"))
	if err != nil || !strings.Contains(string(idx), "orders-api") || !strings.Contains(string(page), sha) {
		t.Fatalf("%s\n%s %v", idx, page, err)
	}
}

func TestLocalOnlyScanRecordsLastScanTime(t *testing.T) {
	root, ws, _ := fixture(t)
	start := time.Now().UTC().Add(-time.Second)
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	info, err := os.Stat(filepath.Join(ws, ".atlas-scan"))
	if err != nil {
		t.Fatal("local-only scan did not record its scan time:", err)
	}
	stamp := info.ModTime().UTC()
	if stamp.Before(start) || stamp.After(time.Now().UTC().Add(time.Second)) {
		t.Fatalf("scan time %s outside expected run window", stamp)
	}
}

func TestLocalOnlyScanRecordsItsRoot(t *testing.T) {
	root, ws, _ := fixture(t)
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	got, err := os.ReadFile(filepath.Join(ws, ".atlas-scan-root"))
	if err != nil || strings.TrimSpace(string(got)) != root {
		t.Fatalf("want scan root %q recorded, got %q (%v)", root, got, err)
	}
}

func TestLocalOnlyGitScanRecordsLastScanTime(t *testing.T) {
	root, ws, _ := fixture(t)
	git(t, ws, "init", "-q", "-b", "main", ".")
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	if _, err := os.Stat(filepath.Join(ws, ".atlas-scan")); err != nil {
		t.Fatal("a local-only git Map still needs its scan time:", err)
	}
}

func TestScanWithAGitRemoteLeavesNoTimestampFileToCommit(t *testing.T) {
	root, ws, _ := fixture(t)
	git(t, ws, "init", "-q", "-b", "main", ".")
	git(t, ws, "remote", "add", "origin", bareRemote(t))
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	if _, err := os.Stat(filepath.Join(ws, ".atlas-scan")); !os.IsNotExist(err) {
		t.Fatal("a remote-backed Map must not gain a scan-time file in CI")
	}
	if _, err := os.Stat(filepath.Join(ws, ".atlas-scan-root")); !os.IsNotExist(err) {
		t.Fatal("a remote-backed Map must not publish a machine-local scan root")
	}
}

func TestScanIsDeterministic(t *testing.T) {
	root, ws, _ := fixture(t)
	atlas(root, ws)
	a, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	atlas(root, ws)
	b, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	if !bytes.Equal(a, b) {
		t.Fatal("map.json differs between scans")
	}
}

func TestScanMapInsideRepositoryDoesNotChurnSHA(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "hub")
	git(t, root, "init", "-q", "-b", "main", repo)
	addOrigin(t, repo)
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"hub\"\nversion = \"0.1.0\"\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	// The Workspace folder (and so the Map) lives inside the scanned Repository.
	ws := filepath.Join(repo, "atlas")
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/hub.git"))
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	before, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	page, _ := os.ReadFile(filepath.Join(ws, "repositories", "acme__hub.md"))
	git(t, repo, "add", "atlas")
	git(t, repo, "commit", "-q", "-m", "map")
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	after, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	pageAfter, _ := os.ReadFile(filepath.Join(ws, "repositories", "acme__hub.md"))
	if !bytes.Equal(before, after) || !bytes.Equal(page, pageAfter) {
		t.Fatal("a commit that only touched the Map folder changed the Map")
	}
}

func TestScanReadsDefaultBranchNotWorkingTree(t *testing.T) {
	root, ws, sha := fixture(t)
	write(t, filepath.Join(root, "orders", "Cargo.toml"), "[package]\nname = \"dirty\"\n")
	atlas(root, ws)
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	if !strings.Contains(string(raw), "orders-api") || !strings.Contains(string(raw), sha) {
		t.Fatal(string(raw))
	}
}

func TestMissingCloneIsReportedAndLeavesPreviousMapIntact(t *testing.T) {
	root, ws, _ := fixture(t)
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	before, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	before = append(before, "\n\n"...) // a rewrite would normalise this away
	write(t, filepath.Join(ws, "map.json"), string(before))
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git", "https://github.com/acme/ghost.git", "https://github.com/acme/phantom.git"))
	code, err := atlas(root, ws)
	if code != 1 || !strings.Contains(err, "acme/ghost") || !strings.Contains(err, "acme/phantom") {
		t.Fatal(code, err)
	}
	if after, _ := os.ReadFile(filepath.Join(ws, "map.json")); !bytes.Equal(before, after) {
		t.Fatal("map.json was rewritten despite a missing clone")
	}
}

func TestScanEmitsStructuredLogEvents(t *testing.T) {
	root, ws, _ := fixture(t)
	code, errOut := atlas(root, ws)
	if code != 0 {
		t.Fatal(code, errOut)
	}
	for _, want := range []string{`level=INFO`, `msg="scan started"`, `msg="scan completed"`, "repositories=1", "units=1"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errOut)
		}
	}
}

func TestScanWarnsAboutUnopenableRepositoryAsStructuredLog(t *testing.T) {
	root, ws, _ := fixture(t)
	atlas(root, ws)
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git", "https://github.com/acme/ghost.git"))
	code, errOut := atlas(root, ws)
	if code != 1 {
		t.Fatal(code, errOut)
	}
	for _, want := range []string{"level=WARN", `msg="repository could not be opened"`, "no clone found", "acme/ghost"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errOut)
		}
	}
	if !strings.Contains(errOut, "repositories could not be opened") {
		t.Errorf("stderr lacks the failure line:\n%s", errOut)
	}
}

func TestScanReportsWhyARepositoryCouldNotBeOpened(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	// A git repository whose only branch is not a default branch.
	feat := filepath.Join(root, "feat")
	git(t, root, "init", "-q", "-b", "feature", feat)
	addOrigin(t, feat)
	write(t, filepath.Join(feat, "a.txt"), "x")
	git(t, feat, "add", ".")
	git(t, feat, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/feat.git"))
	code, err := atlas(root, ws)
	if code != 1 {
		t.Fatal(code)
	}
	if !strings.Contains(err, "cannot determine default branch") ||
		strings.Contains(err, "no clone found") {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(filepath.Join(ws, "map.json")); !os.IsNotExist(statErr) {
		t.Fatal("map.json was written despite unopenable Repositories")
	}
}

func TestInvalidOrMissingWorkspaceYaml(t *testing.T) {
	root, ws, _ := fixture(t)
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML())
	if code, err := atlas(root, ws); code != 1 || !strings.Contains(err, "workspace.yaml") || !strings.Contains(err, "profiles") {
		t.Fatal(code, err)
	}
	if code, err := atlas(root, t.TempDir()); code != 1 || !strings.Contains(err, "workspace.yaml") {
		t.Fatal(code, err)
	}
}

func TestScanRefusesAnUnsafeOrAmbiguousWorkspaceYaml(t *testing.T) {
	profile := func(name, url string) string {
		return "  - name: " + name + "\n    core:\n      - url: \"" + url + "\"\n"
	}
	for _, tc := range []struct{ name, yaml, want, secret string }{
		{"remote URL starting with a dash", "profiles:\n" + profile("main", "--upload-pack=touch /tmp/pwned"), "starts with -", ""},
		{"password in the user part", "profiles:\n" + profile("main", "https://alice:hunter2pass@github.com/acme/orders.git"), "carries credentials", "hunter2pass"},
		{"token as the user", "profiles:\n" + profile("main", "https://glpat-hunter2pass01234567@gitlab.com/acme/orders.git"), "carries credentials", "glpat-"},
		{"duplicate profile name", "profiles:\n" + profile("payments", "git@github.com:acme/orders.git") + profile("payments", "git@github.com:acme/hub.git"), `"payments" is used twice`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, ws, _ := fixture(t)
			write(t, filepath.Join(ws, "workspace.yaml"), tc.yaml)
			code, errOut := atlas(root, ws)
			if code != 1 || !strings.Contains(errOut, "invalid workspace.yaml") {
				t.Fatalf("exit %d, want 1 with an invalid workspace.yaml error:\n%s", code, errOut)
			}
			if !strings.Contains(errOut, tc.want) {
				t.Errorf("stderr lacks %q:\n%s", tc.want, errOut)
			}
			if tc.secret != "" && strings.Contains(errOut, tc.secret) {
				t.Errorf("stderr echoes the credential %q:\n%s", tc.secret, errOut)
			}
		})
	}
}

func TestReposListsWorkspaceRemoteURLs(t *testing.T) {
	_, ws, _ := fixture(t)
	write(t, filepath.Join(ws, "workspace.yaml"),
		profileYAML("git@github.com:acme/orders.git", "https://gitlab.com/acme/billing", "ssh://git@git.acme.dev/team/tools.git"))
	var out, errb bytes.Buffer
	if code := cli.RunIO([]string{"-C", ws, "repos"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	want := []string{"git@github.com:acme/orders.git", "https://gitlab.com/acme/billing", "ssh://git@git.acme.dev/team/tools.git"}
	if got := strings.Split(strings.TrimSpace(out.String()), "\n"); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestReposRejectsMissingWorkspaceYaml(t *testing.T) {
	var out, errb bytes.Buffer
	if code := cli.RunIO([]string{"-C", t.TempDir(), "repos"}, strings.NewReader(""), &out, &errb); code != 1 || !strings.Contains(errb.String(), "workspace.yaml") {
		t.Fatal(code, errb.String())
	}
}

func TestUsage(t *testing.T) {
	var errb bytes.Buffer
	if cli.Run([]string{"scan", "--bogus"}, &errb) != 1 || !strings.Contains(errb.String(), "usage") {
		t.Fatal(errb.String())
	}
}

func TestTwoRepositoriesLinkedByGitDependencyWithPin(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\n[dependencies]\n"+
		"billing-client = { git = \"git@github.com:acme/billing.git\", tag = \"v1.2.0\" }\n"+
		"acme-ghost = \"0.3\"\nserde = \"1.0\"\n")
	git(t, repo, "commit", "-qam", "deps")
	bill := filepath.Join(root, "billing")
	git(t, root, "init", "-q", "-b", "main", bill)
	addOrigin(t, bill)
	write(t, filepath.Join(bill, "Cargo.toml"), "[workspace]\nmembers = [\"crates/*\"]\n")
	write(t, filepath.Join(bill, "crates/billing-client/Cargo.toml"), "[package]\nname = \"billing-client\"\n")
	git(t, bill, "add", ".")
	git(t, bill, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), cli.WorkspaceProfile{Core: []string{"git@github.com:acme/orders.git", "git@github.com:acme/billing.git"},
		Owners: []string{"github.com/acme"}, Prefixes: []string{"acme-"}}.YAML())
	if code, err := atlas(root, ws); code != 0 || !cleanRun(err) {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key               string
			Components        []struct{ Key string }
			DependsOn         []struct{ To, Pin string }
			ExternalLibraries []struct{ Name, Pin string }
			UnresolvedUses    []struct{ Name, Pin string }
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 2 {
		t.Fatal(err, string(raw))
	}
	b, o := m.Units[0], m.Units[1]
	if b.Key != "acme/billing" || len(b.Components) != 1 || b.Components[0].Key != "acme/billing/crates/billing-client" {
		t.Fatalf("%+v", b)
	}
	if len(o.DependsOn) != 1 || o.DependsOn[0].To != "acme/billing" || o.DependsOn[0].Pin != "v1.2.0" ||
		len(o.ExternalLibraries) != 1 || o.ExternalLibraries[0].Name != "serde" ||
		len(o.UnresolvedUses) != 1 || o.UnresolvedUses[0].Name != "acme-ghost" {
		t.Fatalf("%+v", o)
	}
}

type fakeExtractor struct{}

func (fakeExtractor) Name() string       { return "fake" }
func (fakeExtractor) Stage() ports.Stage { return ports.Structure }
func (fakeExtractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	return []domain.UnitFact{{UnitKey: "acme/orders", DisplayName: "orders-api", Kind: domain.Service, Provenance: domain.Extracted,
		Source: domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "fake", Location: "fake.txt"}}}, nil
}

func commit(t *testing.T, repo string) {
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "more")
}

func readMap(t *testing.T, ws string) (m struct {
	Repositories []struct {
		Name      string
		Knowledge bool
	}
	Units []struct {
		Key, DisplayName, Kind, Owner string
		Domains                       []string
		Conflicts                     []struct{ Field, Chosen string }
		Components                    []struct{ Key, DisplayName string }
	}
}, page string) {
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err, string(raw))
	}
	p, _ := os.ReadFile(filepath.Join(ws, "units", "acme__orders.md"))
	return m, string(p)
}

func TestDescriptorCorrectsUnitsAndDeclaresKnowledgeRepository(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, ".atlas.yaml"), "knowledge: true\nunits:\n  - path: \"\"\n    name: Orders\n    kind: Service\n    domains: [Sales]\n"+
		"    components:\n      - {path: src, name: Core}\n  - path: tools/gen\n    name: Generator\n    kind: Tool\n")
	write(t, filepath.Join(repo, "CODEOWNERS"), "* @team-sales\n")
	commit(t, repo)
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	m, page := readMap(t, ws)
	if !m.Repositories[0].Knowledge || len(m.Units) != 2 {
		t.Fatalf("%+v", m)
	}
	gen, orders := m.Units[1], m.Units[0]
	if orders.Key != "acme/orders" {
		gen, orders = orders, gen
	}
	if orders.DisplayName != "Orders" || orders.Kind != "Service" || orders.Owner != "team-sales" || orders.Domains[0] != "Sales" ||
		len(orders.Components) != 1 || orders.Components[0].DisplayName != "Core" || gen.Key != "acme/orders/tools/gen" || gen.Kind != "Tool" {
		t.Fatalf("%+v", m.Units)
	}
	if !strings.Contains(page, "Owner: team-sales") {
		t.Fatal(page)
	}
	// The Descriptor can also remove the Unit Cargo found.
	write(t, filepath.Join(repo, ".atlas.yaml"), "units:\n  - {path: \"\", remove: true}\n")
	commit(t, repo)
	atlas(root, ws)
	if m, _ := readMap(t, ws); len(m.Units) != 0 || m.Repositories[0].Knowledge {
		t.Fatalf("%+v", m)
	}
}

func TestKnowledgeProductAreasInferComponentDomains(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	api := filepath.Join(root, "api")
	git(t, root, "init", "-q", "-b", "main", api)
	addOrigin(t, api)
	for p, c := range map[string]string{
		"Cargo.toml":                       "[workspace]\nmembers = [\"crates/*\"]\n",
		"crates/scheduling/Cargo.toml":     "[package]\nname = \"scheduling\"\n",
		"crates/scheduling/src/lib.rs":     "",
		"crates/portal/Cargo.toml":         "[package]\nname = \"portal-api\"\n",
		"crates/portal/src/lib.rs":         "",
		"crates/audit/Cargo.toml":          "[package]\nname = \"audit\"\n",
		"crates/audit/src/lib.rs":          "",
		"docs/product/areas/audit/spec.md": "# Audit is not Knowledge here\n",
	} {
		write(t, filepath.Join(api, p), c)
	}
	git(t, api, "add", ".")
	git(t, api, "commit", "-q", "-m", "init")
	hub := filepath.Join(root, "hub")
	git(t, root, "init", "-q", "-b", "main", hub)
	addOrigin(t, hub)
	write(t, filepath.Join(hub, "docs/product/areas/scheduling/spec.md"), "# Scheduling\n")
	write(t, filepath.Join(hub, "docs/product/areas/discovery-portal/acceptance.md"), "# Discovery and Portal\n")
	git(t, hub, "add", ".")
	git(t, hub, "commit", "-q", "-m", "areas")
	write(t, filepath.Join(ws, "workspace.yaml"), cli.WorkspaceProfile{Core: []string{"git@github.com:acme/api.git", "git@github.com:acme/hub.git"},
		Knowledge: []string{"git@github.com:acme/hub.git"}}.YAML())
	if code, err := atlas(root, ws); code != 0 || !cleanRun(err) {
		t.Fatal(code, err)
	}

	type unit struct {
		Key        string
		Domains    []string
		Components []struct {
			Key     string
			Domains []string
		}
		Facts []struct {
			Provenance string
			Source     struct{ Extractor string }
		}
	}
	readUnits := func() []unit {
		raw := readFile(t, ws, "map.json")
		var m struct{ Units []unit }
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatal(err)
		}
		return m.Units
	}
	units := readUnits()
	if len(units) != 1 || units[0].Key != "acme/api" {
		t.Fatalf("%+v", units)
	}
	domains := map[string][]string{}
	for _, c := range units[0].Components {
		domains[c.Key] = c.Domains
	}
	if !slices.Equal(domains["acme/api/crates/scheduling"], []string{"scheduling"}) ||
		!slices.Equal(domains["acme/api/crates/portal"], []string{"discovery-portal"}) ||
		len(domains["acme/api/crates/audit"]) != 0 || len(units[0].Domains) != 0 {
		t.Fatalf("%+v", units[0].Components)
	}
	inferred := 0
	for _, f := range units[0].Facts {
		if f.Provenance == "Inferred" && f.Source.Extractor == "product-areas" {
			inferred++
		}
	}
	if inferred != 2 {
		t.Fatalf("want two inferred product-area facts: %+v", units[0].Facts)
	}
	idx := readFile(t, ws, "INDEX.md")
	if !strings.Contains(idx, "- Domain: discovery-portal, scheduling - Repository: acme/api") {
		t.Fatalf("INDEX does not roll Component Domains up to the Unit line:\n%s", idx)
	}
	for _, f := range []string{"scheduling.md", "discovery-portal.md"} {
		if _, err := os.Stat(filepath.Join(ws, "domains", f)); err != nil {
			t.Fatalf("domain page %s: %v", f, err)
		}
	}
	page := readFile(t, ws, "units", "acme__api.md")
	if !strings.Contains(page, "### scheduling (`acme/api/crates/scheduling`)\n\n- Domain: scheduling") ||
		!strings.Contains(page, "### portal-api (`acme/api/crates/portal`)\n\n- Domain: discovery-portal") {
		t.Fatalf("unit page lacks Component Domains:\n%s", page)
	}
	if !strings.Contains(page, "- Inferred: Domain `scheduling` on `acme/api/crates/scheduling` from product-areas") {
		t.Fatalf("unit page does not explain the inferred Domain fact:\n%s", page)
	}

	write(t, filepath.Join(api, ".atlas.yaml"), "units:\n  - path: \"\"\n    components:\n      - path: crates/scheduling\n        domains: [Timetabling]\n")
	commit(t, api)
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	units = readUnits()
	for _, c := range units[0].Components {
		domains[c.Key] = c.Domains
	}
	if !slices.Equal(domains["acme/api/crates/scheduling"], []string{"Timetabling"}) ||
		!slices.Equal(domains["acme/api/crates/portal"], []string{"discovery-portal"}) {
		t.Fatalf("Descriptor must replace the inferred scheduling Domain only: %+v", units[0].Components)
	}
}

func TestOwnerIsBlankWithoutDescriptorOrCodeowners(t *testing.T) {
	root, ws, _ := fixture(t)
	atlas(root, ws)
	if m, _ := readMap(t, ws); m.Units[0].Owner != "" {
		t.Fatalf("%+v", m.Units)
	}
}

func TestConflictingExtractorsAreFlaggedInMapAndUnitPageUntilADescriptorSettlesThem(t *testing.T) {
	defer cli.WithExtractors(fakeExtractor{})()
	root, ws, _ := fixture(t)
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	m, page := readMap(t, ws)
	if c := m.Units[0].Conflicts; len(c) != 1 || c[0].Field != "kind" || !strings.Contains(page, "## Conflicts") || !strings.Contains(page, "per fake") {
		t.Fatalf("%+v\n%s", m.Units[0], page)
	}
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, ".atlas.yaml"), "units:\n  - {path: \"\", kind: App}\n")
	commit(t, repo)
	atlas(root, ws)
	m, page = readMap(t, ws)
	if m.Units[0].Kind != "App" || len(m.Units[0].Conflicts) != 0 || strings.Contains(page, "## Conflicts") {
		t.Fatalf("%+v\n%s", m.Units[0], page)
	}
}

func TestInvalidDescriptorFailsTheScanNamingTheFile(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, ".atlas.yaml"), "units:\n  - kind: Nope\n")
	commit(t, repo)
	if code, err := atlas(root, ws); code != 1 || !strings.Contains(err, ".atlas.yaml") {
		t.Fatal(code, err)
	}
}

func TestFlutterAppDependsOnPinnedGitPackage(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	mk := func(name string, files map[string]string) {
		dir := filepath.Join(root, name)
		git(t, root, "init", "-q", "-b", "main", dir)
		addOrigin(t, dir)
		for p, c := range files {
			write(t, filepath.Join(dir, p), c)
		}
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-q", "-m", "init")
	}
	mk("shop", map[string]string{
		"pubspec.yaml":  "name: shop_app\ndependencies:\n  flutter:\n    sdk: flutter\n  acme_core:\n    git:\n      url: git@github.com:acme/core.git\n      ref: v2.0.0\n  http: ^1.0.0\n",
		"lib/main.dart": "",
	})
	mk("core", map[string]string{"pubspec.yaml": "name: acme_core\n", "lib/core.dart": ""})
	write(t, filepath.Join(ws, "workspace.yaml"), cli.WorkspaceProfile{Core: []string{"git@github.com:acme/shop.git", "git@github.com:acme/core.git"},
		Owners: []string{"github.com/acme"}, Prefixes: []string{"acme_"}}.YAML())
	if code, err := atlas(root, ws); code != 0 || !cleanRun(err) {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key, Kind         string
			DependsOn         []struct{ To, Pin string }
			ExternalLibraries []struct{ Name, Pin string }
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 2 {
		t.Fatal(err, string(raw))
	}
	c, s := m.Units[0], m.Units[1]
	if c.Key != "acme/core" || c.Kind != "Library" || s.Kind != "App" ||
		len(s.DependsOn) != 1 || s.DependsOn[0].To != "acme/core" || s.DependsOn[0].Pin != "v2.0.0" ||
		len(s.ExternalLibraries) != 1 || s.ExternalLibraries[0].Name != "http" {
		t.Fatalf("%+v", m.Units)
	}
}

func TestFlutterNativeRustBuildHookBundlesCargoLibrary(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	mobile := filepath.Join(root, "mobile")
	git(t, root, "init", "-q", "-b", "main", mobile)
	git(t, mobile, "remote", "add", "origin", "git@github.com:apoema-ai/mobile.git")
	for p, c := range map[string]string{
		"pubspec.yaml":  "name: teramigo\ndependencies:\n  flutter:\n    sdk: flutter\n  native_toolchain_rust: ^1.0.7\n",
		"lib/main.dart": "",
		"hook/build.dart": `import 'package:native_toolchain_rust/native_toolchain_rust.dart';

void main(List<String> args) async {
  output.dependencies.add(input.packageRoot.resolve('rust/Cargo.toml'));
  await RustBuilder(assetName: 'notes_core').run(input: input, output: output);
}
`,
		"rust/Cargo.toml": "[package]\nname = \"teramigo-mobile-notes\"\n\n[dependencies]\nnotes-core = { git = \"ssh://git@github.com/apoema-ai/notes-core.git\", tag = \"v0.5.0\" }\n",
		"rust/src/lib.rs": "",
	} {
		write(t, filepath.Join(mobile, p), c)
	}
	git(t, mobile, "add", ".")
	git(t, mobile, "commit", "-q", "-m", "init")
	notes := filepath.Join(root, "notes-core")
	git(t, root, "init", "-q", "-b", "main", notes)
	git(t, notes, "remote", "add", "origin", "git@github.com:apoema-ai/notes-core.git")
	write(t, filepath.Join(notes, "Cargo.toml"), "[package]\nname = \"notes-core\"\n")
	write(t, filepath.Join(notes, "src/lib.rs"), "")
	git(t, notes, "add", ".")
	git(t, notes, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), cli.WorkspaceProfile{Core: []string{"git@github.com:apoema-ai/mobile.git", "git@github.com:apoema-ai/notes-core.git"},
		Owners: []string{"github.com/apoema-ai"}}.YAML())
	if code, err := atlas(root, ws); code != 0 || !cleanRun(err) {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key        string
			DependsOn  []struct{ To, Pin string }
			Bundles    []struct{ To string }
			AffectedBy []string
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 3 {
		t.Fatal(err, string(raw))
	}
	by := map[string]struct {
		Key        string
		DependsOn  []struct{ To, Pin string }
		Bundles    []struct{ To string }
		AffectedBy []string
	}{}
	for _, u := range m.Units {
		by[u.Key] = u
	}
	app, rust, core := by["apoema-ai/mobile"], by["apoema-ai/mobile/rust"], by["apoema-ai/notes-core"]
	if len(app.Bundles) != 1 || app.Bundles[0].To != "apoema-ai/mobile/rust" ||
		len(app.AffectedBy) != 1 || app.AffectedBy[0] != "apoema-ai/mobile/rust" {
		t.Fatalf("app %+v", app)
	}
	if len(rust.DependsOn) != 1 || rust.DependsOn[0].To != "apoema-ai/notes-core" || rust.DependsOn[0].Pin != "v0.5.0" {
		t.Fatalf("rust %+v", rust)
	}
	if core.Key == "" {
		t.Fatalf("units %+v", m.Units)
	}
	page := readFile(t, ws, "units", "apoema-ai__mobile.md")
	if !strings.Contains(page, "## Bundles") || !strings.Contains(page, "`apoema-ai/mobile/rust`") {
		t.Fatalf("unit page lacks the Bundles relationship:\n%s", page)
	}
}

func TestNpmWorkspaceRepositoryLinkedToBunLibraryByGitTag(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	web, ui := filepath.Join(root, "web"), filepath.Join(root, "ui")
	git(t, root, "init", "-q", "-b", "main", web)
	addOrigin(t, web)
	write(t, filepath.Join(web, "package.json"), `{"name":"web","workspaces":["apps/*"]}`)
	write(t, filepath.Join(web, "apps/site/package.json"), `{"name":"@acme/site","dependencies":{
		"@acme/ui":"github:acme/ui#v1.4.0","@acme/ghost":"^1","react":"^18"}}`)
	git(t, web, "add", ".")
	git(t, web, "commit", "-q", "-m", "init")
	git(t, root, "init", "-q", "-b", "main", ui)
	addOrigin(t, ui)
	write(t, filepath.Join(ui, "bun.lock"), "")
	write(t, filepath.Join(ui, "package.json"), `{"name":"@acme/ui"}`)
	git(t, ui, "add", ".")
	git(t, ui, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), cli.WorkspaceProfile{Core: []string{"git@github.com:acme/web.git", "git@github.com:acme/ui.git"},
		Prefixes: []string{"@acme/"}}.YAML())
	if code, err := atlas(root, ws); code != 0 || !cleanRun(err) {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key               string
			Components        []struct{ Key string }
			DependsOn         []struct{ To, Pin string }
			ExternalLibraries []struct{ Name, Pin string }
			UnresolvedUses    []struct{ Name string }
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 2 {
		t.Fatal(err, string(raw))
	}
	u, w := m.Units[0], m.Units[1]
	if u.Key != "acme/ui" || w.Key != "acme/web" || len(w.Components) != 1 || w.Components[0].Key != "acme/web/apps/site" ||
		len(w.DependsOn) != 1 || w.DependsOn[0].To != "acme/ui" || w.DependsOn[0].Pin != "v1.4.0" ||
		len(w.ExternalLibraries) != 1 || w.ExternalLibraries[0].Name != "react" ||
		len(w.UnresolvedUses) != 1 || w.UnresolvedUses[0].Name != "@acme/ghost" {
		t.Fatalf("%+v", m.Units)
	}
}

func TestGoModulesLinkedByTagPinAndReplace(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	mk := func(name string, files map[string]string) {
		dir := filepath.Join(root, name)
		git(t, root, "init", "-q", "-b", "main", dir)
		addOrigin(t, dir)
		for p, c := range files {
			write(t, filepath.Join(dir, p), c)
		}
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-q", "-m", "init")
	}
	mk("orders", map[string]string{
		"go.mod":  "module github.com/acme/orders\n\nrequire (\n\tgithub.com/acme/billing v1.2.0\n\tgithub.com/acme/shared v0.3.0\n\tgithub.com/acme/ghost v0.1.0\n\tgithub.com/acme-labs/x v1.0.0\n\tgithub.com/spf13/cobra v1.8.0\n)\n\nreplace github.com/acme/shared => ../shared\n",
		"main.go": "package main\n\nfunc main() {}\n",
	})
	mk("billing", map[string]string{"go.mod": "module github.com/acme/billing\n"})
	mk("shared", map[string]string{"go.mod": "module github.com/acme/shared\n"})
	write(t, filepath.Join(ws, "workspace.yaml"), cli.WorkspaceProfile{Core: []string{"git@github.com:acme/orders.git", "git@github.com:acme/billing.git", "git@github.com:acme/shared.git"},
		Owners: []string{"github.com/acme"}}.YAML())
	if code, err := atlas(root, ws); code != 0 || !cleanRun(err) {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key, Kind         string
			DependsOn         []struct{ To, Pin string }
			ExternalLibraries []struct{ Name, Pin string }
			UnresolvedUses    []struct{ Name, Pin string }
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 3 {
		t.Fatal(err, string(raw))
	}
	o := m.Units[1]
	if o.Key != "acme/orders" || o.Kind != "Tool" ||
		len(o.DependsOn) != 2 || o.DependsOn[0].To != "acme/billing" || o.DependsOn[0].Pin != "v1.2.0" ||
		o.DependsOn[1].To != "acme/shared" || o.DependsOn[1].Pin != "v0.3.0" ||
		len(o.ExternalLibraries) != 2 || o.ExternalLibraries[0].Name != "github.com/acme-labs/x" || o.ExternalLibraries[1].Name != "github.com/spf13/cobra" ||
		len(o.UnresolvedUses) != 1 || o.UnresolvedUses[0].Name != "github.com/acme/ghost" {
		t.Fatalf("%+v", o)
	}
}

func TestRequirementHistoryFromCommitMessages(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "Cargo.toml"), "[workspace]\nmembers = [\"crates/*\"]\n")
	write(t, filepath.Join(repo, "crates/billing/Cargo.toml"), "[package]\nname = \"billing\"\n")
	write(t, filepath.Join(repo, "crates/ledger/Cargo.toml"), "[package]\nname = \"ledger\"\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "REQ-1 workspace")
	write(t, filepath.Join(repo, "crates/billing/src.rs"), "x")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "Add invoices", "-m", "Implements REQ-7 and REQ-8.")
	write(t, filepath.Join(repo, "crates/ledger/src.rs"), "x")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "no id here")
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git")+"requirements:\n  pattern: 'REQ-[0-9]+'\n")
	if code, err := atlas(root, ws); code != 0 || !strings.Contains(err, "using commit messages") {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		RequirementHistory struct {
			Source  string
			Partial bool
		}
		Units []struct {
			Requirements []struct {
				ID, Source string
				Commits    []string
			}
			Components []struct {
				Key          string
				Requirements []struct{ ID string }
			}
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 1 {
		t.Fatal(err, string(raw))
	}
	if m.RequirementHistory.Source != "commit" || !m.RequirementHistory.Partial {
		t.Fatalf("%+v", m.RequirementHistory)
	}
	u := m.Units[0]
	ids := ""
	for _, r := range u.Requirements {
		if r.Source != "commit" || len(r.Commits) != 1 {
			t.Fatalf("%+v", r)
		}
		ids += r.ID + " "
	}
	if ids != "REQ-1 REQ-7 REQ-8 " {
		t.Fatal(ids)
	}
	for _, c := range u.Components {
		got := ""
		for _, r := range c.Requirements {
			got += r.ID + " "
		}
		want := map[string]string{"acme/orders/crates/billing": "REQ-1 REQ-7 REQ-8 ", "acme/orders/crates/ledger": "REQ-1 "}[c.Key]
		if got != want {
			t.Fatalf("%s: %q want %q", c.Key, got, want)
		}
	}
	page, _ := os.ReadFile(filepath.Join(ws, "units", "acme__orders.md"))
	if !strings.Contains(string(page), "Requirement history") {
		t.Fatal(string(page))
	}
}

func TestNoPatternMeansNoRequirementHistory(t *testing.T) {
	root, ws, _ := fixture(t)
	atlas(root, ws)
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	if !strings.Contains(string(raw), `"requirementHistory": null`) {
		t.Fatal(string(raw))
	}
}

func TestInvalidRequirementPatternIsReported(t *testing.T) {
	root, ws, _ := fixture(t)
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git")+"requirements:\n  pattern: '['\n")
	if code, err := atlas(root, ws); code != 1 || !strings.Contains(err, "requirements.pattern") {
		t.Fatal(code, err)
	}
}

func TestScanMatchesConsumerToProviderAndListsUnresolved(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	mk := func(folder string, files map[string]string) {
		repo := filepath.Join(root, folder)
		git(t, root, "init", "-q", "-b", "main", repo)
		addOrigin(t, repo)
		for p, c := range files {
			write(t, filepath.Join(repo, p), c)
		}
		git(t, repo, "add", ".")
		git(t, repo, "commit", "-q", "-m", "init")
	}
	mk("billing", map[string]string{
		"Cargo.toml":   "[package]\nname = \"billing\"\n",
		"openapi.yaml": "openapi: 3.0.0\ninfo:\n  title: Billing API\n",
	})
	mk("orders", map[string]string{
		"Cargo.toml":      "[package]\nname = \"orders\"\n",
		"k8s/deploy.yaml": "env:\n  - name: BILLING_SERVICE_URL\n  - name: ACME_SHIPPING_URL\n    value: hunter2\n",
	})
	write(t, filepath.Join(ws, "workspace.yaml"), cli.WorkspaceProfile{Core: []string{"git@github.com:acme/billing.git", "git@github.com:acme/orders.git"},
		Prefixes: []string{"acme-"}}.YAML())
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key        string
			Interfaces []struct{ Kind, Name string }
			Calls      []struct{ To, Via, Provenance string }
			Unresolved []struct{ Name string } `json:"unresolvedUses"`
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 2 {
		t.Fatal(err, string(raw))
	}
	b, o := m.Units[0], m.Units[1]
	// The crate provides its published package plus the OpenAPI HTTP Interface.
	if len(b.Interfaces) != 2 {
		t.Fatalf("%+v", b)
	}
	var httpSeen, pkgSeen bool
	for _, in := range b.Interfaces {
		httpSeen = httpSeen || (in.Kind == "HTTP" && in.Name == "Billing API")
		pkgSeen = pkgSeen || (in.Kind == "package" && in.Name == "billing")
	}
	if !httpSeen || !pkgSeen {
		t.Fatalf("%+v", b.Interfaces)
	}
	if len(o.Calls) != 1 || o.Calls[0].To != "acme/billing" || o.Calls[0].Provenance != "Inferred" ||
		len(o.Unresolved) != 1 || o.Unresolved[0].Name != "ACME_SHIPPING_URL" || strings.Contains(string(raw), "hunter2") {
		t.Fatalf("%+v", o)
	}
	// The consumer's page lists the Interface it uses.
	page, err := os.ReadFile(filepath.Join(ws, "units", "acme__orders.md"))
	if err != nil || !strings.Contains(string(page), "## Interfaces used") ||
		!strings.Contains(string(page), "`acme/billing` via `BILLING_SERVICE_URL` (Inferred)") {
		t.Fatalf("%s %v", page, err)
	}
}

func TestPinnedContractConventionLinksToProviderOpenAPI(t *testing.T) {
	root, ws := t.TempDir(), t.TempDir()
	for name, files := range map[string]map[string]string{
		"billing": {"Cargo.toml": "[package]\nname = \"billing\"\nversion = \"0.1.0\"\n", "openapi.yaml": "openapi: 3.0.0\ninfo:\n  title: Billing API\n"},
		"web":     {"Cargo.toml": "[package]\nname = \"web\"\nversion = \"0.1.0\"\n", "contract.pin.json": `{"provider":"acme/billing","tag":"billing-contract-v1.4.0","asset":"openapi.yaml"}`},
	} {
		repo := filepath.Join(root, name)
		git(t, root, "init", "-q", "-b", "main", repo)
		addOrigin(t, repo)
		for f, c := range files {
			write(t, filepath.Join(repo, f), c)
		}
		git(t, repo, "add", ".")
		git(t, repo, "commit", "-q", "-m", "init")
	}
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/billing.git", "git@github.com:acme/web.git")+
		"conventions:\n  - name: pinned-contract\n    file: contract.pin.json\n    fields: {provider: provider, tag: tag, asset: asset}\n")
	if code, msg := atlas(root, ws); code != 0 {
		t.Fatal(code, msg)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key             string
			PinnedContracts []struct{ Provider, Asset, Pin, To, Interface string }
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, u := range m.Units {
		if u.Key == "acme/web" {
			if len(u.PinnedContracts) != 1 || u.PinnedContracts[0] != (struct{ Provider, Asset, Pin, To, Interface string }{"acme/billing", "openapi.yaml", "billing-contract-v1.4.0", "acme/billing", "Billing API"}) {
				t.Fatalf("%+v", u)
			}
			return
		}
	}
	t.Fatal("web unit missing", string(raw))
}

func TestInvalidConventionRuleFailsConfigValidation(t *testing.T) {
	root, ws, _ := fixture(t)
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orders.git")+"conventions:\n  - name: pin\n    file: x.json\n    fields: {provider: p}\n")
	code, msg := atlas(root, ws)
	if code != 1 || !strings.Contains(msg, "conventions[0]: fields.tag") {
		t.Fatal(code, msg)
	}
}

type entryPointExtractor struct{}

func (entryPointExtractor) Name() string       { return "entrypoints" }
func (entryPointExtractor) Stage() ports.Stage { return ports.Surface }
func (entryPointExtractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	return []domain.UnitFact{{UnitKey: "acme/orders", DisplayName: "orders-api", Kind: domain.Service, Provenance: domain.Extracted,
		Source: domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "entrypoints", Location: "routes.go"},
		EntryPoints: []domain.EntryPoint{
			{Kind: domain.RouteEntry, Name: "GET /orders", Source: domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "entrypoints", Location: "routes.go"}},
			{Component: "acme/orders/crates/billing", Kind: domain.HandlerEntry, Name: "BillingHandler", Source: domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "entrypoints", Location: "billing/handler.go"}},
		}}}, nil
}

func TestEntryPointsRenderOnUnitPageAndInMapJSON(t *testing.T) {
	defer cli.WithExtractors(entryPointExtractor{})()
	root, ws, _ := fixture(t)
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct {
			Key         string
			EntryPoints []struct {
				Component, Kind, Name string
			}
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 1 {
		t.Fatal(err, string(raw))
	}
	eps := m.Units[0].EntryPoints
	if len(eps) != 2 || eps[0].Kind != "route" || eps[0].Name != "GET /orders" || eps[0].Component != "" ||
		eps[1].Kind != "handler" || eps[1].Component != "acme/orders/crates/billing" {
		t.Fatalf("%+v", eps)
	}
	page, _ := os.ReadFile(filepath.Join(ws, "units", "acme__orders.md"))
	if !strings.Contains(string(page), "## Entry points") ||
		!strings.Contains(string(page), "route `GET /orders`") ||
		!strings.Contains(string(page), "handler `BillingHandler`") {
		t.Fatal(string(page))
	}
}

type groupedEntryExtractor struct{}

func (groupedEntryExtractor) Name() string       { return "grouped" }
func (groupedEntryExtractor) Stage() ports.Stage { return ports.Surface }
func (groupedEntryExtractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	src := func(line int) domain.Source {
		return domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "grouped", Location: "api.yaml", Line: line}
	}
	ref := &domain.InterfaceRef{Kind: domain.HTTP, Name: "Orders API"}
	eps := []domain.EntryPoint{{Kind: domain.CommandEntry, Name: "orders serve", Source: src(0), URL: "https://github.com/o/r/blob/s/cli.go"}}
	for i := 0; i < 300; i++ {
		eps = append(eps, domain.EntryPoint{Kind: domain.OperationEntry, Name: fmt.Sprintf("GET /o%d", i), Source: src(i + 1), Interface: ref, URL: fmt.Sprintf("https://github.com/o/r/blob/s/api.yaml#L%d", i+1)})
	}
	eps = append(eps, domain.EntryPoint{Kind: domain.OperationEntry, Name: "<img src=x> `x` [a](http://evil)", Source: src(9), Interface: ref})
	return []domain.UnitFact{{UnitKey: "acme/orders", DisplayName: "orders-api", Kind: domain.Service, Provenance: domain.Extracted, Source: src(0), EntryPoints: eps}}, nil
}

func TestUnitPageGroupsEntryPointsUnderTheirInterface(t *testing.T) {
	defer cli.WithExtractors(groupedEntryExtractor{})()
	root, ws, _ := fixture(t)
	// An unknown host gives no links, so the page shows plain locations.
	git(t, filepath.Join(root, "orders"), "remote", "set-url", "origin", "https://git.example.com/acme/orders.git")
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML("https://git.example.com/acme/orders.git"))
	if code, err := atlas(root, ws); code != 0 {
		t.Fatal(code, err)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "units", "acme__orders.md"))
	page := string(raw)
	i := strings.Index(page, "## Entry points")
	if i < 0 {
		t.Fatal(page)
	}
	sec := page[i:]
	if j := strings.Index(sec[3:], "\n## "); j >= 0 {
		sec = sec[:j+3]
	}
	for _, want := range []string{"### HTTP `Orders API`", "### Commands", "- `GET /o299` (`api.yaml:300`)", "- `orders serve` (`api.yaml`)", "- ``<img src=x> `x` [a](http://evil)`` (`api.yaml:9`)"} {
		if !strings.Contains(sec, want) {
			t.Errorf("missing %q in\n%s", want, sec)
		}
	}
	if n := strings.Count(sec, "- `GET /o"); n != 300 {
		t.Errorf("%d operation lines, want 300", n)
	}
	if strings.Index(sec, "### Commands") < strings.Index(sec, "- `GET /o299`") {
		t.Error("commands group must follow the Interface groups")
	}
}

// addOrigin gives the clone at dir the origin git@github.com:acme/<folder>.git, the remote fixtures list in
// workspace.yaml, as a scan matches Core Repositories to clones by origin.
func addOrigin(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "remote", "add", "origin", "git@github.com:acme/"+filepath.Base(dir)+".git")
}
