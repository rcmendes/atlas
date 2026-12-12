// Package harness installs the atlas skill and /atlas-enrich command into the global skills
// folder of each agent harness found under a home folder. Nothing is written elsewhere.
package harness

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rcmendes/atlas/internal/buildinfo"
)

//go:embed assets/*.md
var assets embed.FS

type harness struct {
	// Key is the --harness flag value.
	Key  string
	Name string
	// Root is relative to home; the harness counts as installed when it exists.
	Root string
	// Dir is relative to home and holds the skills and commands folders; it can differ
	// from Root when the harness reads skills from a shared folder.
	Dir string
	// Skills and Commands are relative to Dir. A harness with no Commands folder gets the
	// command as a second skill.
	Skills, Commands string
}

var harnesses = []harness{
	{Key: "claude", Name: "Claude Code", Root: ".claude", Dir: ".claude", Skills: "skills", Commands: "commands"},
	{Key: "devin", Name: "Devin", Root: ".config/devin", Dir: ".config/devin", Skills: "skills", Commands: ""},
	// Codex reads personal skills from ~/.agents/skills (docs/skills.md); ~/.codex is kept
	// only as the detection marker, and ~/.codex/skills is the deprecated legacy path.
	{Key: "codex", Name: "Codex", Root: ".codex", Dir: ".agents", Skills: "skills", Commands: ""},
}

// Keys returns the valid --harness values.
func Keys() []string {
	keys := make([]string, len(harnesses))
	for i, h := range harnesses {
		keys[i] = h.Key
	}
	return keys
}

// stampPrefix starts the line that records which Atlas version wrote an installed file, so
// doctor can tell skill files left behind by an older binary.
const stampPrefix = "<!-- atlas-version: "

// stamp puts the version line right after the frontmatter, which harnesses need first.
func stamp(body []byte, version string) []byte {
	line := stampPrefix + version + " -->\n"
	s := string(body)
	if strings.HasPrefix(s, "---\n") {
		if end := strings.Index(s[4:], "\n---\n"); end >= 0 {
			cut := 4 + end + len("\n---\n")
			return []byte(s[:cut] + line + s[cut:])
		}
	}
	return []byte(line + s)
}

// InstalledVersion returns the Atlas version recorded in an installed file, or "" when the
// file has no stamp (written before v0.17, or by hand).
func InstalledVersion(body string) string {
	i := strings.Index(body, stampPrefix)
	if i < 0 {
		return ""
	}
	rest := body[i+len(stampPrefix):]
	end := strings.Index(rest, " -->")
	if end < 0 {
		return ""
	}
	return rest[:end]
}

// Install writes the skill and command into every selected harness found under home and
// returns the files written, each stamped with this binary's version. An empty only selects
// every harness; otherwise only the named Keys are considered, and an unknown key is an error.
// The files name no Workspace: the skill finds the Map from the checkout or through the
// Workspace list (ADR-0010).
func Install(home string, only []string) ([]string, error) {
	selected, err := selectFound(home, only)
	if err != nil {
		return nil, err
	}
	version, _ := buildinfo.Resolve()
	var written []string
	for _, h := range selected {
		for path, asset := range h.files(home) {
			body, err := assets.ReadFile(asset)
			if err != nil {
				return written, err
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return written, err
			}
			if err := os.WriteFile(path, stamp(body, version), 0o644); err != nil {
				return written, fmt.Errorf("%s: %w", h.Name, err)
			}
			written = append(written, path)
		}
	}
	sort.Strings(written)
	return written, nil
}

// Found names the harnesses Install would write into: those found under home, limited to
// only when it is not empty. An unknown key is an error.
func Found(home string, only []string) ([]string, error) {
	selected, err := selectFound(home, only)
	names := make([]string, len(selected))
	for i, h := range selected {
		names[i] = h.Name
	}
	return names, err
}

func selectFound(home string, only []string) ([]harness, error) {
	want := map[string]bool{}
	for _, k := range only {
		want[k] = true
		known := false
		for _, h := range harnesses {
			known = known || h.Key == k
		}
		if !known {
			return nil, fmt.Errorf("unknown harness %q (valid: %s)", k, strings.Join(Keys(), ", "))
		}
	}
	var out []harness
	for _, h := range harnesses {
		if len(want) != 0 && !want[h.Key] {
			continue
		}
		if st, err := os.Stat(filepath.Join(home, filepath.FromSlash(h.Root))); err != nil || !st.IsDir() {
			continue
		}
		out = append(out, h)
	}
	return out, nil
}

// files maps each file Install writes for h to the asset it is copied from.
func (h harness) files(home string) map[string]string {
	dir := filepath.Join(home, filepath.FromSlash(h.Dir))
	files := map[string]string{
		filepath.Join(dir, h.Skills, "atlas", "SKILL.md"): "assets/skill.md",
	}
	if h.Commands != "" {
		files[filepath.Join(dir, h.Commands, "atlas-enrich.md")] = "assets/enrich-command.md"
	} else {
		files[filepath.Join(dir, h.Skills, "atlas-enrich", "SKILL.md")] = "assets/enrich-skill.md"
	}
	return files
}

// Target is a harness found under home and the files Install writes for it, sorted.
type Target struct {
	Name  string
	Files []string
}

// Targets lists every harness found under home, so a health check can look for what Install wrote.
func Targets(home string) []Target {
	var out []Target
	for _, h := range harnesses {
		if st, err := os.Stat(filepath.Join(home, filepath.FromSlash(h.Root))); err != nil || !st.IsDir() {
			continue
		}
		t := Target{Name: h.Name}
		for path := range h.files(home) {
			t.Files = append(t.Files, path)
		}
		sort.Strings(t.Files)
		out = append(out, t)
	}
	return out
}
