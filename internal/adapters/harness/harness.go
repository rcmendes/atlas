// Package harness installs the atlas skill and /atlas-enrich command into the global skills
// folder of each agent harness found under a home folder. Nothing is written elsewhere.
package harness

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/apoema/atlas/internal/domain"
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

// Install writes the skill and command into every selected harness found under home and
// returns the files written. An empty only selects every harness; otherwise only the
// named Keys are considered, and an unknown key is an error.
func Install(home string, mapURL domain.MapURL, ws domain.WorkspaceName, only []string) ([]string, error) {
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
	var selected []harness
	for _, h := range harnesses {
		if len(want) == 0 || want[h.Key] {
			selected = append(selected, h)
		}
	}
	repl := strings.NewReplacer("{{MAP_URL}}", string(mapURL), "{{WORKSPACE}}", string(ws))
	var written []string
	for _, h := range selected {
		root := filepath.Join(home, filepath.FromSlash(h.Root))
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			continue
		}
		dir := filepath.Join(home, filepath.FromSlash(h.Dir))
		files := map[string]string{
			filepath.Join(dir, h.Skills, "atlas", "SKILL.md"): "assets/skill.md",
		}
		if h.Commands != "" {
			files[filepath.Join(dir, h.Commands, "atlas-enrich.md")] = "assets/enrich-command.md"
		} else {
			files[filepath.Join(dir, h.Skills, "atlas-enrich", "SKILL.md")] = "assets/enrich-skill.md"
		}
		for path, asset := range files {
			body, err := assets.ReadFile(asset)
			if err != nil {
				return written, err
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return written, err
			}
			if err := os.WriteFile(path, []byte(repl.Replace(string(body))), 0o644); err != nil {
				return written, fmt.Errorf("%s: %w", h.Name, err)
			}
			written = append(written, path)
		}
	}
	return written, nil
}

// workspaceLine reads the Workspace name back from an installed skill's Config section.
func workspaceLine(body string) domain.WorkspaceName {
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, "- Workspace: `") && strings.HasSuffix(l, "`") {
			if ws, err := domain.WorkspaceNameFrom(strings.TrimSuffix(strings.TrimPrefix(l, "- Workspace: `"), "`")); err == nil {
				return ws
			}
		}
	}
	return ""
}

// Rewire regenerates the atlas skill and command of every harness that already has them,
// pointing the Config at url — for example after a local Map is published to a remote.
// Harnesses without the skill are left alone; nothing is created.
func Rewire(home string, url domain.MapURL) ([]string, error) {
	var written []string
	for _, h := range harnesses {
		root := filepath.Join(home, filepath.FromSlash(h.Root))
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			continue
		}
		dir := filepath.Join(home, filepath.FromSlash(h.Dir))
		skillPath := filepath.Join(dir, h.Skills, "atlas", "SKILL.md")
		installed, err := os.ReadFile(skillPath)
		if err != nil {
			continue // not installed here
		}
		ws := workspaceLine(string(installed))
		if ws == "" {
			continue
		}
		files := map[string]string{
			skillPath: "assets/skill.md",
		}
		if h.Commands != "" {
			files[filepath.Join(dir, h.Commands, "atlas-enrich.md")] = "assets/enrich-command.md"
		} else {
			files[filepath.Join(dir, h.Skills, "atlas-enrich", "SKILL.md")] = "assets/enrich-skill.md"
		}
		for path, asset := range files {
			if _, err := os.Stat(path); err != nil {
				continue
			}
			body, err := assets.ReadFile(asset)
			if err != nil {
				return written, err
			}
			repl := strings.NewReplacer("{{MAP_URL}}", string(url), "{{WORKSPACE}}", string(ws))
			if err := os.WriteFile(path, []byte(repl.Replace(string(body))), 0o644); err != nil {
				return written, fmt.Errorf("%s: %w", h.Name, err)
			}
			written = append(written, path)
		}
	}
	return written, nil
}
