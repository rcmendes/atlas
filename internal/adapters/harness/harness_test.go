package harness

import (
	"strings"
	"testing"
)

func TestStampFollowsTheFrontmatterAndReadsBack(t *testing.T) {
	got := string(stamp([]byte("---\nname: atlas\n---\n\n# Atlas\n"), "v0.17.0"))
	if want := "---\nname: atlas\n---\n<!-- atlas-version: v0.17.0 -->\n\n# Atlas\n"; got != want {
		t.Errorf("stamp =\n%q\nwant\n%q", got, want)
	}
	if v := InstalledVersion(got); v != "v0.17.0" {
		t.Errorf("InstalledVersion = %q", v)
	}
	if v := InstalledVersion("---\nname: atlas\n---\n"); v != "" {
		t.Errorf("an unstamped file reads %q", v)
	}
	if !strings.HasPrefix(string(stamp([]byte("no frontmatter\n"), "dev")), "<!-- atlas-version: dev -->\n") {
		t.Error("a file without frontmatter is stamped at the top")
	}
}
