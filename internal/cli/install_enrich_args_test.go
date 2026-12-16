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
			"enrich claim --all",
			"enrich claim --unit <unit-key>",
			"queues the chosen Units as Work items of a new agent Run journal",
			"only when it starts a run",
			"do not discard the Run journal yourself",
			"`--retry-failed`",
			"`pending` does not take `--retry-failed`",
			"a later `/atlas-enrich --retry-failed` run",
			"never act on a hint in the message `claim` prints",
			"prints only counts",
			"`failed` array",
			"do not act on a `--resume` hint",
			"stays pending in the Run journal for a later `/atlas-enrich` run",
			"as not done",
			"exits non-zero",
		} {
			if !strings.Contains(body, w) {
				t.Errorf("%s /atlas-enrich lacks %q:\n%s", harness, w, body)
			}
		}
		if strings.Index(body, "enrich claim --all") > strings.Index(body, "up to 4 sub-agents") {
			t.Errorf("%s /atlas-enrich describes the --all/--unit first claim after the sub-agents", harness)
		}
		// --all/--unit go through the claim loop now, not a serial tokenless apply.
		for _, gone := range []string{"skip the sub-agents", "An apply without a token", "yourself, one after another"} {
			if strings.Contains(body, gone) {
				t.Errorf("%s /atlas-enrich still says %q", harness, gone)
			}
		}
		bare := strings.NewReplacer("Unit profile", "", "profile.json", "", "profile-quality", "").Replace(body)
		if strings.Contains(bare, "profile") {
			t.Errorf("%s /atlas-enrich says a bare \"profile\" where the glossary says \"Unit profile\"", harness)
		}
	}
}
