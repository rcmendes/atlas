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

// playbook returns the text of one Playbook section of the installed skill.
func playbook(t *testing.T, heading string) string {
	t.Helper()
	body, err := assets.ReadFile("assets/skill.md")
	if err != nil {
		t.Fatalf("ReadFile(assets/skill.md): %v", err)
	}
	text := string(body)
	start := strings.Index(text, heading)
	if start < 0 {
		t.Fatalf("skill has no %q section", heading)
	}
	rest := text[start+len(heading):]
	if end := strings.Index(rest, "\n## "); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

func TestSkillPlaybooksStateTheKindAwareImpactRule(t *testing.T) {
	for _, heading := range []string{"## Playbook 2: Impact analysis", "## Playbook 3: Scope definition"} {
		section := playbook(t, heading)
		for _, want := range []string{
			"Depends on and Bundles transitively",
			"Calls",
			"Publishes / Consumes",
			"one hop",
			"separately",
			"never in one",
		} {
			if !strings.Contains(section, want) {
				t.Errorf("%q does not contain %q", heading, want)
			}
		}
	}
}

func TestSkillHasNoTwoHopLimit(t *testing.T) {
	body, err := assets.ReadFile("assets/skill.md")
	if err != nil {
		t.Fatalf("ReadFile(assets/skill.md): %v", err)
	}
	if strings.Contains(strings.ToLower(string(body)), "two hops") {
		t.Error("skill.md still states a two hops limit")
	}
}
