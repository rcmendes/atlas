package maprepo_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/maprepo"
)

func author(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "log", "-1", "--format=%an <%ae>").CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	return strings.TrimSpace(string(out))
}

// A configured identity (CI's bot, the user) authors Map commits; atlas@localhost only fills in
// where git has none, so a commit never fails for lack of one.
func TestCommitsUseTheConfiguredIdentityElseAFallback(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "none"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	if _, err := maprepo.EnsureRepo(dir); err != nil {
		t.Fatal(err)
	}
	if got := author(t, dir); got != "atlas <atlas@localhost>" {
		t.Errorf("fallback author = %q", got)
	}
	for _, kv := range [][]string{{"user.name", "atlas[bot]"}, {"user.email", "atlas@users.noreply.github.com"}} {
		if out, err := exec.Command("git", "-C", dir, "config", kv[0], kv[1]).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "map.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, err := maprepo.CommitDedicated(dir, "refresh"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if got := author(t, dir); got != "atlas[bot] <atlas@users.noreply.github.com>" {
		t.Errorf("configured author = %q", got)
	}
}
