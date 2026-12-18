package config_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/domain"
)

// hintOf returns the profiles block an old-form refusal carries, from its first "profiles:" line on.
func hintOf(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		t.Fatal("old-form workspace.yaml loaded, want it refused")
	}
	msg := err.Error()
	if !strings.HasPrefix(msg, "invalid workspace.yaml") {
		t.Fatalf("error %q does not name workspace.yaml", msg)
	}
	i := strings.Index(msg, "profiles:\n")
	if i < 0 {
		t.Fatalf("error carries no profiles block:\n%s", msg)
	}
	return msg[i:]
}

func TestTheOldFormIsRefusedWithAnEquivalentDefaultProfile(t *testing.T) {
	_, err := load(t, "repositories:\n"+
		"  - git@github.com:acme/orders.git\n"+
		"  - https://gitlab.com/acme/platform/billing.git\n"+
		"  - git@github.com:acme-labs/hub.git\n"+
		"knowledge:\n  - git@github.com:acme-labs/hub.git\n"+
		"internal:\n  prefixes: [\"@acme/\", acme-]\n  git_orgs: [acme, acme-labs]\n"+
		"exclude: [spikes]\n")
	hint := hintOf(t, err)
	want := "profiles:\n" +
		"  - name: default\n" +
		"    core:\n" +
		"      - url: \"git@github.com:acme/orders.git\"\n" +
		"      - url: \"https://gitlab.com/acme/platform/billing.git\"\n" +
		"      - url: \"git@github.com:acme-labs/hub.git\"\n" +
		"        knowledge: true\n" +
		"    owners: [\"github.com/acme\", \"gitlab.com/acme\", \"github.com/acme-labs\"]\n" +
		"    prefixes: [\"@acme/\", \"acme-\"]\n"
	if hint != want {
		t.Fatalf("Load(old form) hint =\n%s\nwant\n%s", hint, want)
	}
	// The hint is itself a valid workspace.yaml holding the old values.
	w, err := load(t, hint)
	if err != nil {
		t.Fatalf("Load(hint) = %v", err)
	}
	p, _ := w.WorkspaceProfile("default")
	if !slices.Equal(w.Repositories, []domain.RepositoryName{"acme/orders", "acme/platform/billing", "acme-labs/hub"}) ||
		!slices.Equal(w.Knowledge, []domain.RepositoryName{"acme-labs/hub"}) ||
		!slices.Equal(p.Prefixes, []string{"@acme/", "acme-"}) {
		t.Errorf("Load(hint) = %+v", w)
	}
}

func TestAnOldOrgMatchingNoOldRemoteGetsAPlaceholderHost(t *testing.T) {
	_, err := load(t, "repositories: [git@github.com:acme/orders.git]\ninternal:\n  git_orgs: [acme, globex]\n")
	hint := hintOf(t, err)
	if !strings.Contains(hint, `owners: ["github.com/acme", "<host>/globex"]`) {
		t.Errorf("Load(old form) hint lacks the placeholder owner:\n%s", hint)
	}
	if !strings.Contains(err.Error(), "<host>") || strings.Count(err.Error(), "<host>") < 2 {
		t.Errorf("Load(old form) error does not say what to put for <host>:\n%s", err)
	}
}

func TestEachOldKeyAloneIsRefused(t *testing.T) {
	for _, extra := range []string{"repositories: []\n", "internal:\n", "knowledge: []\n"} {
		if _, err := load(t, orders+extra); err == nil || !strings.Contains(err.Error(), "profiles:\n  - name: default") {
			t.Errorf("Load(profiles + %q) = %v, want the old-form refusal", extra, err)
		}
	}
}

func TestTheOldFormHintNeverEchoesCredentials(t *testing.T) {
	_, err := load(t, "repositories:\n  - https://alice:hunter2pass@github.com/acme/orders.git\n")
	if err == nil || strings.Contains(err.Error(), "hunter2pass") || !strings.Contains(err.Error(), "carries credentials") {
		t.Errorf("Load(old form with a credentialed remote) = %v, want a credentials error without the secret", err)
	}
}

func TestTheOldFormHintNeverEchoesAQueryToken(t *testing.T) {
	_, err := load(t, "repositories:\n  - https://gitlab.com/acme/orders.git?private_token=hunter2pass\n")
	if err == nil || strings.Contains(err.Error(), "hunter2pass") || !strings.Contains(err.Error(), "query string or fragment") {
		t.Errorf("Load(old form with a query token) = %v, want a query error without the secret", err)
	}
}
