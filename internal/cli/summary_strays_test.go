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

func TestScanSummaryNamesASecondCloneOfACoreRepositoryAsADuplicate(t *testing.T) {
	withTerminalStderr(t)
	root, ws := summaryFixture(t)
	strayClone(t, root, "orders-copy", "https://github.com/acme/orders.git")
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	out := stderr.String()
	if want := "  orders-copy (github.com/acme/orders): duplicate clone of Core Repository acme/orders"; !strings.Contains(out, want) {
		t.Errorf("summary lacks %q:\n%s", want, out)
	}
	if !strings.Contains(out, "folder=orders-copy status=duplicate") {
		t.Errorf("the log does not name the second clone as a duplicate:\n%s", out)
	}
	if strings.Contains(out, "orders-copy (github.com/acme/orders): unlisted") {
		t.Errorf("a listed origin is called unlisted:\n%s", out)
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
	// These do not parse as URLs, so the credentials must go before parsing.
	strayClone(t, root, "badescape", "https://user:p%zz@github.com/acme/badescape")
	strayClone(t, root, "spaced", "https://user:p ss@github.com/acme/spaced")
	strayClone(t, root, "scplike", "user:pw@host:acme/scplike")
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	out := stderr.String()
	for _, secret := range []string{"s3cret", "user:", "p%zz", "p ss", "pw@"} {
		if strings.Contains(out, secret) {
			t.Errorf("a stray clone's credential %q reached stderr:\n%s", secret, out)
		}
	}
	for _, want := range []string{
		"secretive (github.com/acme/secretive): unlisted",
		"badescape (github.com/acme/badescape): unlisted",
		"spaced (github.com/acme/spaced): unlisted",
		"scplike (host/acme/scplike): unlisted",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("summary lacks %q, the stray named by its remote without credentials:\n%s", want, out)
		}
	}
}
