package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rcmendes/atlas/internal/config"
	"github.com/rcmendes/atlas/internal/ports"
)

// unitFailingProvider answers every Unit with a valid profile except the one whose key it is told to refuse,
// which fails with a permanent (non Retryable) error.
type unitFailingProvider struct {
	mu      sync.Mutex
	refuse  string
	attempt []string
	calls   int
}

func (p *unitFailingProvider) Profile(_ context.Context, in []byte) ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	if p.refuse != "" && strings.Contains(string(in), p.refuse) {
		p.attempt = append(p.attempt, p.refuse)
		return nil, errors.New("model refused the Unit")
	}
	return []byte(enrichReply), nil
}

func (p *unitFailingProvider) profileCalls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

// threeUnitMapRepository scans three Repositories into a Workspace that is a dedicated Map repository with
// the scan committed, and returns it.
func threeUnitMapRepository(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	root, ws := t.TempDir(), t.TempDir()
	var core []string
	for _, name := range []string{"orders", "billing", "shipping"} {
		repo := filepath.Join(root, name)
		runGit(t, root, "init", "-q", "-b", "main", repo)
		addOrigin(t, repo)
		cargo := "[package]\nname = \"" + name + "-api\"\nversion = \"0.1.0\"\n"
		if err := os.WriteFile(filepath.Join(repo, "Cargo.toml"), []byte(cargo), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(t, repo, "add", ".")
		runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "init")
		core = append(core, "git@github.com:acme/"+name+".git")
	}
	yaml := profileYAML(core...) + "enrichment:\n  provider: anthropic\n  model: some-model\n"
	if err := os.WriteFile(filepath.Join(ws, "workspace.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"-C", ws, "scan", "--root", root}, &bytes.Buffer{}); code != 0 {
		t.Fatal("scan failed")
	}
	runGit(t, ws, "init", "-q", "-b", "main")
	runGit(t, ws, "add", "-A")
	runGit(t, ws, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "scan")
	return ws
}

func withUnitFailingProvider(t *testing.T, refuse string) *unitFailingProvider {
	t.Helper()
	p := &unitFailingProvider{refuse: refuse}
	old := newProvider
	newProvider = func(config.Enrichment) (ports.ProfileProvider, error) { return p, nil }
	t.Cleanup(func() { newProvider = old })
	return p
}

func TestPartialEnrichmentCommitsTheSuccessesAndExitsNonZero(t *testing.T) {
	ws := threeUnitMapRepository(t)
	withUnitFailingProvider(t, "acme/billing")
	code, out, errs := runEnrich(t, ws)
	if code != 1 {
		t.Fatalf("exit %d, want 1:\n%s%s", code, out, errs)
	}
	if !strings.Contains(errs, "acme/billing: failed on its first attempt, not retried (permanent failure): model refused the Unit") {
		t.Errorf("stderr does not name the failed Unit with its reason:\n%s", errs)
	}
	if !strings.Contains(out, `committed "atlas enrich: refresh Unit profiles"`) {
		t.Errorf("stdout lacks the commit line:\n%s", out)
	}
	files, err := exec.Command("git", "-C", ws, "show", "--name-only", "--format=%s", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	got := string(files)
	if !strings.HasPrefix(got, "atlas enrich: refresh Unit profiles") {
		t.Fatalf("HEAD is not the enrich commit:\n%s", got)
	}
	for _, want := range []string{"units/acme__orders.md", "units/acme__shipping.md"} {
		if !strings.Contains(got, want) {
			t.Errorf("enrich commit lacks %s:\n%s", want, got)
		}
	}
	if strings.Contains(got, "units/acme__billing.md") {
		t.Errorf("enrich commit holds the failed Unit's page:\n%s", got)
	}
}

func TestResumeAfterAPartialEnrichmentRetriesOnlyTheFailedUnit(t *testing.T) {
	ws := threeUnitMapRepository(t)
	withUnitFailingProvider(t, "acme/billing")
	if code, out, errs := runEnrich(t, ws); code != 1 {
		t.Fatalf("partial run: exit %d:\n%s%s", code, out, errs)
	}
	p := withUnitFailingProvider(t, "")
	code, out, errs := runEnrichWith(t, ws, "--resume")
	if code != 0 {
		t.Fatalf("enrich --resume: exit %d:\n%s%s", code, out, errs)
	}
	if strings.Count(out, "enriched ") != 1 || !strings.Contains(out, "enriched acme/billing") {
		t.Errorf("--resume should enrich only acme/billing:\n%s", out)
	}
	if n := p.profileCalls(); n != 1 {
		t.Errorf("--resume made %d Profile calls, want exactly 1 (the failed Unit)", n)
	}
}

func TestFullyEnrichedRunExitsZeroAndLeavesNoJournal(t *testing.T) {
	ws := threeUnitMapRepository(t)
	withUnitFailingProvider(t, "")
	if code, out, errs := runEnrich(t, ws); code != 0 {
		t.Fatalf("exit %d:\n%s%s", code, out, errs)
	}
	// A plain run is not refused with an unfinished Run journal.
	if code, out, errs := runEnrich(t, ws); code != 0 {
		t.Fatalf("second run: exit %d:\n%s%s", code, out, errs)
	}
}
