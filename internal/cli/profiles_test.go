package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const twoProfiles = "profiles:\n" +
	"  - name: payments\n" +
	"    core:\n" +
	"      - url: git@github.com:acme/orders.git\n" +
	"      - url: git@github.com:acme/billing.git\n" +
	"    owners: [github.com/acme]\n" +
	"    prefixes: [com.acme]\n" +
	"  - name: everything\n" +
	"    core:\n" +
	"      - url: git@github.com:acme/billing.git\n" +
	"      - url: https://gitlab.com/acme/platform/tools\n" +
	"    owners: [gitlab.com/acme/platform]\n"

func reposOutput(t *testing.T, out string) []string {
	t.Helper()
	return strings.Split(strings.TrimSpace(out), "\n")
}

func TestReposListsTheUnionOfEveryProfileCoreRepositoriesOnce(t *testing.T) {
	ws := t.TempDir()
	write(t, filepath.Join(ws, "workspace.yaml"), twoProfiles)
	code, out, errOut := runCLI([]string{"-C", ws, "repos"}, "")
	if code != 0 {
		t.Fatalf("atlas repos = %d, %s", code, errOut)
	}
	want := []string{"git@github.com:acme/orders.git", "git@github.com:acme/billing.git", "https://gitlab.com/acme/platform/tools"}
	if got := reposOutput(t, out); !slices.Equal(got, want) {
		t.Fatalf("atlas repos printed %q, want %q", got, want)
	}
}

func TestReposWithAProfilePrintsOnlyItsCoreRepositories(t *testing.T) {
	ws := t.TempDir()
	write(t, filepath.Join(ws, "workspace.yaml"), twoProfiles)
	code, out, errOut := runCLI([]string{"-C", ws, "repos", "--profile", "everything"}, "")
	if code != 0 {
		t.Fatalf("atlas repos --profile everything = %d, %s", code, errOut)
	}
	want := []string{"git@github.com:acme/billing.git", "https://gitlab.com/acme/platform/tools"}
	if got := reposOutput(t, out); !slices.Equal(got, want) {
		t.Fatalf("atlas repos --profile everything printed %q, want %q", got, want)
	}
}

func TestReposWithAnUnknownProfileListsTheKnownOnes(t *testing.T) {
	ws := t.TempDir()
	write(t, filepath.Join(ws, "workspace.yaml"), twoProfiles)
	code, out, errOut := runCLI([]string{"-C", ws, "repos", "--profile", "nope"}, "")
	if code == 0 || out != "" || !strings.Contains(errOut, `"nope"`) || !strings.Contains(errOut, "payments, everything") {
		t.Fatalf("atlas repos --profile nope = %d, stdout %q, stderr %q; want a non-zero exit naming the known profiles", code, out, errOut)
	}
}

func TestACoreRepositoryFlaggedInAProfileIsAKnowledgeRepository(t *testing.T) {
	root, ws, _ := fixture(t)
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: docs\n    core:\n      - url: git@github.com:acme/orders.git\n        knowledge: true\n")
	if code, errOut := atlas(root, ws); code != 0 || !cleanRun(errOut) {
		t.Fatalf("atlas scan = %d, %s", code, errOut)
	}
	if m, _ := readMap(t, ws); len(m.Repositories) != 1 || m.Repositories[0].Name != "acme/orders" || !m.Repositories[0].Knowledge {
		t.Fatalf("map.json Repositories = %+v, want acme/orders as a Knowledge repository", m.Repositories)
	}
}

func TestOneRepositoryNameOnTwoHostsIsRefused(t *testing.T) {
	ws := t.TempDir()
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n"+
		"  - name: a\n    core:\n      - url: git@github.com:acme/orders.git\n"+
		"  - name: b\n    core:\n      - url: https://gitlab.com/acme/orders\n      - url: https://github.com/acme/orders\n")
	code, _, errOut := runCLI([]string{"-C", ws, "repos"}, "")
	if code == 0 || !strings.Contains(errOut, "profiles[1].core[0]") || !strings.Contains(errOut, "same folder") {
		t.Fatalf("atlas repos = %d, %s; want gitlab.com/acme/orders refused beside github.com/acme/orders", code, errOut)
	}
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n"+
		"  - name: a\n    core:\n      - url: git@github.com:acme/orders.git\n"+
		"  - name: b\n    core:\n      - url: https://github.com/acme/orders\n      - url: https://github.com/acme/orders\n")
	code, out, errOut := runCLI([]string{"-C", ws, "repos", "--profile", "b"}, "")
	if want := []string{"https://github.com/acme/orders"}; code != 0 || !slices.Equal(reposOutput(t, out), want) {
		t.Fatalf("atlas repos --profile b = %d, %q, %s; want %q", code, out, errOut, want)
	}
}

func TestScanClassifiesInternalByAnyProfileOwnersAndPrefixes(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"orders-api\"\n[dependencies]\n"+
		"billing-client = { git = \"git@github.com:acme/billing.git\", tag = \"v1.2.0\" }\n"+
		"tools = { git = \"https://gitlab.com/acme/platform/tools.git\" }\n"+
		"labs = { git = \"https://github.com/acme-labs/labs.git\" }\n"+
		"acme-ghost = \"0.3\"\nserde = \"1.0\"\n")
	git(t, repo, "commit", "-qam", "deps")
	bill := filepath.Join(root, "billing")
	git(t, root, "init", "-q", "-b", "main", bill)
	addOrigin(t, bill)
	write(t, filepath.Join(bill, "Cargo.toml"), "[package]\nname = \"billing-client\"\n")
	git(t, bill, "add", ".")
	git(t, bill, "commit", "-q", "-m", "init")
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n"+
		"  - name: payments\n    core:\n      - url: git@github.com:acme/orders.git\n      - url: git@github.com:acme/billing.git\n"+
		"    owners: [github.com/acme]\n"+
		"  - name: platform\n    core:\n      - url: git@github.com:acme/orders.git\n"+
		"    owners: [gitlab.com/acme/platform]\n    prefixes: [acme-]\n")
	if code, errOut := atlas(root, ws); code != 0 || !cleanRun(errOut) {
		t.Fatalf("atlas scan = %d, %s", code, errOut)
	}
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Units []struct {
			Key                               string
			DependsOn                         []struct{ To, Pin string }
			ExternalLibraries, UnresolvedUses []struct{ Name string }
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err, string(raw))
	}
	names := func(ds []struct{ Name string }) []string {
		var out []string
		for _, d := range ds {
			out = append(out, d.Name)
		}
		slices.Sort(out)
		return out
	}
	for _, u := range m.Units {
		if u.Key != "acme/orders" {
			continue
		}
		if len(u.DependsOn) != 1 || u.DependsOn[0].To != "acme/billing" || u.DependsOn[0].Pin != "v1.2.0" {
			t.Errorf("acme/orders DependsOn = %+v, want acme/billing at v1.2.0 (git URL under github.com/acme)", u.DependsOn)
		}
		if got, want := names(u.UnresolvedUses), []string{"acme-ghost", "tools"}; !slices.Equal(got, want) {
			t.Errorf("acme/orders UnresolvedUses = %q, want %q (Internal by prefix acme- and owner gitlab.com/acme/platform)", got, want)
		}
		if got, want := names(u.ExternalLibraries), []string{"labs", "serde"}; !slices.Equal(got, want) {
			t.Errorf("acme/orders ExternalLibraries = %q, want %q", got, want)
		}
		return
	}
	t.Fatalf("map.json has no acme/orders Unit: %s", raw)
}

func TestProfilesWithNoCoreRepositoriesAreRefused(t *testing.T) {
	ws := t.TempDir()
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: empty\n")
	if code, _, errOut := runCLI([]string{"-C", ws, "repos"}, ""); code == 0 || !strings.Contains(errOut, "at least one") {
		t.Fatalf("atlas repos = %d, %s; want a refusal", code, errOut)
	}
}

func TestScanRecordsTheWorkspaceProfilesThatListEachRepository(t *testing.T) {
	root, ws, _ := fixture(t)
	bill := filepath.Join(root, "billing")
	git(t, root, "init", "-q", "-b", "main", bill)
	addOrigin(t, bill)
	write(t, filepath.Join(bill, "Cargo.toml"), "[package]\nname = \"billing-client\"\n")
	git(t, bill, "add", ".")
	git(t, bill, "commit", "-q", "-m", "init")
	membership := func() map[string][]string {
		t.Helper()
		if code, errOut := atlas(root, ws); code != 0 || !cleanRun(errOut) {
			t.Fatalf("atlas scan = %d, %s", code, errOut)
		}
		raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Repositories []struct {
				Name     string
				Profiles []string
			}
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		got := map[string][]string{}
		for _, r := range m.Repositories {
			got[r.Name] = r.Profiles
		}
		return got
	}
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n"+
		"  - name: payments\n    core:\n      - url: git@github.com:acme/orders.git\n      - url: git@github.com:acme/billing.git\n"+
		"  - name: platform\n    core:\n      - url: git@github.com:acme/orders.git\n")
	got := membership()
	if !slices.Equal(got["acme/orders"], []string{"payments", "platform"}) || !slices.Equal(got["acme/billing"], []string{"payments"}) {
		t.Fatalf("map.json profiles by Repository = %v, want acme/orders in payments and platform, acme/billing in payments", got)
	}
	page, err := os.ReadFile(filepath.Join(ws, "repositories", "acme__orders.md"))
	if err != nil || !strings.Contains(string(page), "- Workspace profiles: payments, platform\n") {
		t.Fatalf("repositories/acme__orders.md = %q, %v; want a Workspace profiles line naming payments and platform", page, err)
	}

	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n"+
		"  - name: payments\n    core:\n      - url: git@github.com:acme/billing.git\n"+
		"  - name: platform\n    core:\n      - url: git@github.com:acme/orders.git\n      - url: git@github.com:acme/billing.git\n")
	got = membership()
	if !slices.Equal(got["acme/orders"], []string{"platform"}) || !slices.Equal(got["acme/billing"], []string{"payments", "platform"}) {
		t.Fatalf("map.json profiles by Repository after editing the profiles = %v, want acme/orders in platform, acme/billing in payments and platform", got)
	}
}
