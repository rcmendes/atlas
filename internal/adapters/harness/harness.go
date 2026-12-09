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
	Name string
	// Root is relative to home; the harness counts as installed when it exists.
	Root string
	// Skills and Commands are relative to Root. A harness with no Commands folder gets the
	// command as a second skill.
	Skills, Commands string
}

var harnesses = []harness{
	{"Claude Code", ".claude", "skills", "commands"},
	{"Devin", ".config/devin", "skills", ""},
	{"Codex", ".codex", "skills", ""},
}

// Install writes the skill and command into every harness found under home and returns the
// files written.
func Install(home string, mapURL domain.MapURL, ws domain.WorkspaceName) ([]string, error) {
	repl := strings.NewReplacer("{{MAP_URL}}", string(mapURL), "{{WORKSPACE}}", string(ws))
	var written []string
	for _, h := range harnesses {
		root := filepath.Join(home, filepath.FromSlash(h.Root))
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			continue
		}
		files := map[string]string{
			filepath.Join(root, h.Skills, "atlas", "SKILL.md"): "assets/skill.md",
		}
		if h.Commands != "" {
			files[filepath.Join(root, h.Commands, "atlas-enrich.md")] = "assets/enrich-command.md"
		} else {
			files[filepath.Join(root, h.Skills, "atlas-enrich", "SKILL.md")] = "assets/enrich-skill.md"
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
