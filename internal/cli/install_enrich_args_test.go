package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// enrichPaths are the rendered /atlas-enrich files per harness; claude has a real command,
// codex and devin only a skill, which has no argument placeholder.
var enrichPaths = map[string]string{
	"claude": ".claude/commands/atlas-enrich.md",
	"devin":  ".config/devin/skills/atlas-enrich/SKILL.md",
	"codex":  ".agents/skills/atlas-enrich/SKILL.md",
}

func TestEnrichCommandForwardsArgumentsPerHarness(t *testing.T) {
	for name, args := range map[string][]string{
		"workspace":  {"--workspace", "work"},
		"in-repo":    nil,
		"local-only": {"--map", "git@github.com:acme/map.git", "--workspace", "work"},
	} {
		home := t.TempDir()
		for _, d := range []string{".claude", ".config/devin", ".codex"} {
			os.MkdirAll(filepath.Join(home, d), 0o755)
		}
		if code, out := runInstall(t, home, args...); code != 0 {
			t.Fatal(out)
		}
		for harness, p := range enrichPaths {
			body := read(t, filepath.Join(home, p))
			var want []string
			if harness == "claude" {
				want = []string{"$ARGUMENTS"}
			} else {
				want = []string{"flags the user passed", "`--all`", "`--unit <unit-key>`"}
			}
			want = append(want, "glossary change", "profile-quality pass")
			for _, w := range want {
				if !strings.Contains(body, w) {
					t.Errorf("%s/%s /atlas-enrich lacks %q:\n%s", name, harness, w, body)
				}
			}
			if harness != "claude" && strings.Contains(body, "$ARGUMENTS") {
				t.Errorf("%s/%s has a placeholder its harness cannot substitute", name, harness)
			}
		}
	}
}
