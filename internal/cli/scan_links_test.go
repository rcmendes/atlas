package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// scanLinked scans a one-Repository Workspace whose clone and workspace.yaml have the given origin, and an
// OpenAPI file at a path with a space; it returns the SHA, the Entry point URLs, map.json and the summary text.
func scanLinked(t *testing.T, remote string) (sha string, urls []string, mapJSON, summary string) {
	t.Helper()
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "my api/openapi.yaml"), "openapi: 3.0.0\ninfo:\n  title: Orders API\npaths:\n  /orders:\n    get: {}\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "api")
	git(t, repo, "remote", "set-url", "origin", remote)
	// workspace.yaml lists the remote without credentials, as a maintainer writes it.
	write(t, filepath.Join(ws, "workspace.yaml"), profileYAML(regexp.MustCompile(`//[^/@]+@`).ReplaceAllString(remote, "//")))
	sha = git(t, repo, "rev-parse", "HEAD")
	code, out, errOut := scanCLI(root, ws)
	if code != 0 {
		t.Fatalf("exit %d: %s%s", code, out, errOut)
	}
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	var m struct {
		Units []struct{ EntryPoints []struct{ URL string } }
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Units) != 1 {
		t.Fatal(err, string(raw))
	}
	for _, e := range m.Units[0].EntryPoints {
		urls = append(urls, e.URL)
	}
	md, _ := filepath.Glob(filepath.Join(ws, "*", "*.md"))
	all := string(raw)
	for _, f := range md {
		b, _ := os.ReadFile(f)
		all += string(b)
	}
	return sha, urls, all, out + errOut
}

func TestScanLinksEntryPointsAtTheScannedSHAPerHost(t *testing.T) {
	for _, tc := range []struct{ remote, format string }{
		{"https://github.com/acme/orders.git", "https://github.com/acme/orders/blob/%s/my%%20api/openapi.yaml#L6"},
		{"git@github.com:acme/orders.git", "https://github.com/acme/orders/blob/%s/my%%20api/openapi.yaml#L6"},
		{"https://gitlab.com/acme/orders.git", "https://gitlab.com/acme/orders/-/blob/%s/my%%20api/openapi.yaml#L6"},
		{"git@gitlab.com:acme/orders.git", "https://gitlab.com/acme/orders/-/blob/%s/my%%20api/openapi.yaml#L6"},
		{"https://bitbucket.org/acme/orders.git", "https://bitbucket.org/acme/orders/src/%s/my%%20api/openapi.yaml#lines-6"},
		{"git@bitbucket.org:acme/orders.git", "https://bitbucket.org/acme/orders/src/%s/my%%20api/openapi.yaml#lines-6"},
	} {
		sha, urls, _, _ := scanLinked(t, tc.remote)
		want := strings.Replace(tc.format, "%s", sha, 1)
		want = strings.ReplaceAll(want, "%%", "%")
		if len(urls) != 1 || urls[0] != want {
			t.Errorf("%s: got %v, want %s", tc.remote, urls, want)
		}
	}
}

func TestScanGivesNoLinkAndNamesTheRepositoryOnUnknownHost(t *testing.T) {
	for _, remote := range []string{"https://git.example.com/acme/orders.git"} {
		_, urls, _, out := scanLinked(t, remote)
		if len(urls) != 1 || urls[0] != "" {
			t.Errorf("%q: got %v, want one entry point with no URL", remote, urls)
		}
		if !strings.Contains(out, "repository=acme/orders") || !strings.Contains(out, "no links") {
			t.Errorf("%q: summary does not name the Repository:\n%s", remote, out)
		}
	}
}

func TestScanNeverPublishesRemoteCredentials(t *testing.T) {
	_, urls, all, _ := scanLinked(t, "https://user:secret@github.com/acme/orders.git")
	if len(urls) != 1 || !strings.HasPrefix(urls[0], "https://github.com/acme/orders/blob/") {
		t.Fatalf("got %v", urls)
	}
	if strings.Contains(all, "secret") || strings.Contains(all, "user:") {
		t.Error("a credential reached the Map")
	}
}

func TestUnitPageLinksEntryPointsToTheirFile(t *testing.T) {
	root, ws, _ := fixture(t)
	repo := filepath.Join(root, "orders")
	write(t, filepath.Join(repo, "openapi.yaml"), "openapi: 3.0.0\ninfo:\n  title: Orders API\npaths:\n  /orders:\n    get: {}\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "api")
	git(t, repo, "remote", "set-url", "origin", "https://github.com/acme/orders.git")
	sha := git(t, repo, "rev-parse", "HEAD")
	if code, out, errOut := scanCLI(root, ws); code != 0 {
		t.Fatalf("exit %d: %s%s", code, out, errOut)
	}
	pages, _ := filepath.Glob(filepath.Join(ws, "units", "*.md"))
	var all string
	for _, p := range pages {
		b, _ := os.ReadFile(p)
		all += string(b)
	}
	want := "- `GET /orders` ([openapi.yaml:6](https://github.com/acme/orders/blob/" + sha + "/openapi.yaml#L6))"
	if !strings.Contains(all, "### HTTP `Orders API`") || !strings.Contains(all, want) {
		t.Fatalf("want %q in\n%s", want, all)
	}
}
