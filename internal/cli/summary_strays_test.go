package cli

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func strayClone(t *testing.T, root, folder, remote string) {
	t.Helper()
	dir := filepath.Join(root, folder)
	summaryGit(t, root, "init", "-q", "-b", "main", dir)
	summaryGit(t, dir, "remote", "add", "origin", remote)
}

func TestScanSummaryNamesEachStrayCloneAsUnlistedOrExcluded(t *testing.T) {
	withTerminalStderr(t)
	root, ws := summaryFixture(t)
	strayClone(t, root, "scratch", "git@github.com:acme/scratch.git")
	strayClone(t, root, "lib", "https://gitlab.com/acme/vendored/lib.git")
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), WorkspaceProfile{
		Core: []string{"git@github.com:acme/orders.git"}, ExcludedOwners: []string{"gitlab.com/acme/vendored"},
	}.YAML())
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	out := stderr.String()
	for _, want := range []string{
		"Skipped clones: 2",
		"  scratch (github.com/acme/scratch): unlisted in every Workspace profile",
		`  lib (gitlab.com/acme/vendored/lib): excluded by excluded Git owner gitlab.com/acme/vendored of Workspace profile "default"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("summary lacks %q:\n%s", want, out)
		}
	}
}

func TestAFailedScanSummaryStillNamesStrayClones(t *testing.T) {
	withTerminalStderr(t)
	root, ws := summaryFixture(t)
	// A typo in the profile: the clone of acme/orders is unlisted, and acme/orderz has no clone.
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), profileYAML("git@github.com:acme/orderz.git"))
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code == 0 {
		t.Fatal("scan succeeded with a Core Repository that has no clone")
	}
	if out := stderr.String(); !strings.Contains(out, "  orders (github.com/acme/orders): unlisted") {
		t.Errorf("the failed scan's summary does not name the unlisted clone:\n%s", out)
	}
}

func TestStrayCloneCredentialsNeverReachTheSummaryOrLog(t *testing.T) {
	withTerminalStderr(t)
	root, ws := summaryFixture(t)
	strayClone(t, root, "secretive", "https://user:s3cret@github.com/acme/secretive.git")
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	out := stderr.String()
	if strings.Contains(out, "s3cret") || strings.Contains(out, "user:") {
		t.Errorf("a stray clone's credential reached stderr:\n%s", out)
	}
	if !strings.Contains(out, "secretive (github.com/acme/secretive): unlisted") {
		t.Errorf("the stray clone is not named by its remote without credentials:\n%s", out)
	}
}
