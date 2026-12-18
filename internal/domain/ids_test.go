package domain_test

import (
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/domain"
)

func TestRepositoryNameOfRemote(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:acme/orders.git":      "acme/orders",
		"https://github.com/acme/orders":      "acme/orders",
		"https://gitlab.com/g/sub/orders.git": "g/sub/orders",
	} {
		got, err := domain.RepositoryNameOfRemote(in)
		if err != nil || string(got) != want {
			t.Errorf("%s: got %q %v", in, got, err)
		}
	}
	if _, err := domain.RepositoryNameOfRemote("nonsense"); err == nil {
		t.Error("want error")
	}
}

func TestRemoteIdentityDropsCredentialsEvenWhenTheURLDoesNotParse(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:acme/orders.git":         "github.com/acme/orders",
		"ssh://git@github.com/acme/orders.git":   "github.com/acme/orders",
		"https://github.com/acme/orders/":        "github.com/acme/orders",
		"https://user:s3cret@GitHub.com/a/b.git": "github.com/a/b",
		"https://user:p%zz@github.com/a/b":       "github.com/a/b",
		"https://user:p ss@github.com/a/b":       "github.com/a/b",
		"user:pw@host:a/b":                       "host/a/b",
		"https://user:p@ss/w%zz@github.com/a/b":  "github.com/a/b",
		"file:///tmp/orders":                     "file/tmp/orders",
	} {
		if got := domain.RemoteIdentity(in); got != want {
			t.Errorf("RemoteIdentity(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUnitKey(t *testing.T) {
	if k, _ := domain.UnitKeyOf("acme/orders", "libs/x"); k != "acme/orders/libs/x" {
		t.Error(k)
	}
	if _, err := domain.UnitKeyFrom(""); err == nil {
		t.Error("want error")
	}
	if n, _ := domain.RepositoryNameFrom("acme/orders"); n.Folder() != "orders" {
		t.Error(n.Folder())
	}
}

func TestHostAndEnvVarNameValidate(t *testing.T) {
	if h, err := domain.HostFrom("Billing-Svc"); err != nil || h != "billing-svc" {
		t.Fatal(h, err)
	}
	for _, bad := range []string{"", "a b", "a/b", "{host}"} {
		if _, err := domain.HostFrom(bad); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := domain.EnvVarNameFrom("BILLING_URL"); err != nil {
		t.Fatal(err)
	}
	if _, err := domain.EnvVarNameFrom("billing_url"); err == nil {
		t.Fatal("lower-case accepted")
	}
}

func TestWorkspaceNameRefusesRunsBecauseItIsTheRunJournalFolder(t *testing.T) {
	for _, name := range []string{"runs", "Runs", "RUNS"} {
		_, err := domain.WorkspaceNameFrom(name)
		if err == nil || !strings.Contains(err.Error(), "runs") {
			t.Errorf("WorkspaceNameFrom(%q) = %v, want an error saying runs is reserved for Run journals", name, err)
		}
	}
	if got, err := domain.WorkspaceNameFrom("acme-runs"); err != nil || got != "acme-runs" {
		t.Errorf("WorkspaceNameFrom(%q) = %q, %v, want it accepted", "acme-runs", got, err)
	}
}

func TestGitOwnerOfRemoteIsHostPlusNamespacePath(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:acme/x.git":              "github.com/acme",
		"https://github.com/acme/x":              "github.com/acme",
		"ssh://git@GitHub.com:22/acme/x.git":     "github.com/acme",
		"gitlab.com/acme/platform/x":             "gitlab.com/acme/platform",
		"https://gitlab.com/acme/platform/x.git": "gitlab.com/acme/platform",
	} {
		got, err := domain.GitOwnerOfRemote(in)
		if err != nil || string(got) != want {
			t.Errorf("GitOwnerOfRemote(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "acme/x", "https://github.com/x", "git@github.com:x.git"} {
		if got, err := domain.GitOwnerOfRemote(in); err == nil {
			t.Errorf("GitOwnerOfRemote(%q) = %q, want an error", in, got)
		}
	}
}

func TestGitOwnerFromTakesAHostAndANamespacePath(t *testing.T) {
	for in, want := range map[string]string{
		"github.com/acme":          "github.com/acme",
		"GitLab.com/acme/platform": "gitlab.com/acme/platform",
		" github.com/acme/ ":       "github.com/acme",
	} {
		if got, err := domain.GitOwnerFrom(in); err != nil || string(got) != want {
			t.Errorf("GitOwnerFrom(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "acme", "github.com", "github.com/", "github.com//acme", "github.com/ac me"} {
		if got, err := domain.GitOwnerFrom(in); err == nil {
			t.Errorf("GitOwnerFrom(%q) = %q, want an error", in, got)
		}
	}
}
