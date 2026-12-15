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
	for name, args := range map[string][]string{"skill only": nil} {
		home := t.TempDir()
		for _, d := range []string{".claude", ".config/devin", ".codex"} {
			if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
				t.Fatal(err)
			}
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

func TestEnrichTextRunsUpToFourSubAgentsThatClaimUnits(t *testing.T) {
	home := t.TempDir()
	for _, d := range []string{".claude", ".config/devin", ".codex"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if code, out := runInstall(t, home); code != 0 {
		t.Fatal(out)
	}
	for harness, p := range enrichPaths {
		body := read(t, filepath.Join(home, p))
		for _, w := range []string{
			`enrich claim`, `enrich apply`, `enrich fail`, `enrich status`,
			"up to 4 sub-agents", "no Unit pending",
			"does not support sub-agents", "one agent",
			"only for a Unit not queued in an earlier agent Run journal",
			"not claimed by this caller",
			"still holds them in its Run journal",
			"prints only counts",
			"`failed` array",
			"do not act on the `--resume` / `--fresh` hint",
			"stays pending in the Run journal for a later `/atlas-enrich` run",
			"as not done",
			"exits non-zero",
		} {
			if !strings.Contains(body, w) {
				t.Errorf("%s /atlas-enrich lacks %q:\n%s", harness, w, body)
			}
		}
		if strings.Index(body, "not claimed by this caller") > strings.Index(body, "up to 4 sub-agents") {
			t.Errorf("%s /atlas-enrich describes --all/--unit after the sub-agents", harness)
		}
		bare := strings.NewReplacer("Unit profile", "", "profile.json", "", "profile-quality", "").Replace(body)
		if strings.Contains(bare, "profile") {
			t.Errorf("%s /atlas-enrich says a bare \"profile\" where the glossary says \"Unit profile\"", harness)
		}
	}
}
