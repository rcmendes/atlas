// Package harness installs the atlas skill and /atlas-enrich command into the global skills
// folder of each agent harness found under a home folder. Nothing is written elsewhere.
package harness

import (
	"bytes"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/template"

	"github.com/rcmendes/atlas/internal/domain"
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

// MapConfig is the Map location written into the installed skill and command. An empty
// MapURL means the Map is local-only: agents read WorkspaceDir in place and never clone,
// pull, commit or push.
type MapConfig struct {
	MapURL       domain.MapURL
	Workspace    domain.WorkspaceName
	WorkspaceDir string
}

// Install writes the skill and command into every selected harness found under home and
// returns the files written. An empty only selects every harness; otherwise only the
// named Keys are considered, and an unknown key is an error.
//
// A zero MapConfig installs the Workspace-agnostic skill, which finds an in-Repository Map
// from the checkout. It never replaces a Workspace-specific skill: those are returned in
// kept instead.
func Install(home string, cfg MapConfig, only []string) (written, kept []string, err error) {
	agnostic := cfg == MapConfig{}
	want := map[string]bool{}
	for _, k := range only {
		want[k] = true
		known := false
		for _, h := range harnesses {
			known = known || h.Key == k
		}
		if !known {
			return nil, nil, fmt.Errorf("unknown harness %q (valid: %s)", k, strings.Join(Keys(), ", "))
		}
	}
	var selected []harness
	for _, h := range harnesses {
		if len(want) == 0 || want[h.Key] {
			selected = append(selected, h)
		}
	}
	var view assetView
	if !agnostic {
		if view, err = newView(home, cfg); err != nil {
			return nil, nil, err
		}
	}
	for _, h := range selected {
		root := filepath.Join(home, filepath.FromSlash(h.Root))
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			continue
		}
		dir := filepath.Join(home, filepath.FromSlash(h.Dir))
		skillPath := filepath.Join(dir, h.Skills, "atlas", "SKILL.md")
		if installed, err := os.ReadFile(skillPath); agnostic && err == nil && workspaceLine(string(installed)) != "" {
			kept = append(kept, skillPath)
			continue
		}
		prefix := "assets/"
		if agnostic {
			prefix = "assets/inrepo-"
		}
		for path, asset := range h.files(home, prefix) {
			body, err := render(asset, view)
			if err != nil {
				return written, kept, err
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return written, kept, err
			}
			if err := os.WriteFile(path, body, 0o644); err != nil {
				return written, kept, fmt.Errorf("%s: %w", h.Name, err)
			}
			written = append(written, path)
		}
	}
	return written, kept, nil
}

// files maps each file Install writes for h to the asset it is rendered from; prefix is
// "assets/" for a Workspace install and "assets/inrepo-" for the Workspace-agnostic one.
func (h harness) files(home, prefix string) map[string]string {
	dir := filepath.Join(home, filepath.FromSlash(h.Dir))
	files := map[string]string{
		filepath.Join(dir, h.Skills, "atlas", "SKILL.md"): prefix + "skill.md",
	}
	if h.Commands != "" {
		files[filepath.Join(dir, h.Commands, "atlas-enrich.md")] = prefix + "enrich-command.md"
	} else {
		files[filepath.Join(dir, h.Skills, "atlas-enrich", "SKILL.md")] = prefix + "enrich-skill.md"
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
		for path := range h.files(home, "assets/") {
			t.Files = append(t.Files, path)
		}
		sort.Strings(t.Files)
		out = append(out, t)
	}
	return out
}

type assetView struct {
	MapURL            string
	Workspace         string
	WorkspaceDir      string
	MapURLShell       string
	WorkspaceDirShell string
}

func newView(home string, cfg MapConfig) (assetView, error) {
	if cfg.Workspace == "" {
		return assetView{}, fmt.Errorf("workspace name is required")
	}
	if cfg.WorkspaceDir == "" {
		return assetView{}, fmt.Errorf("workspace folder is required")
	}
	wsAbs, err := filepath.Abs(cfg.WorkspaceDir)
	if err != nil {
		return assetView{}, err
	}
	return assetView{
		MapURL:            string(cfg.MapURL),
		Workspace:         string(cfg.Workspace),
		WorkspaceDir:      displayPath(home, wsAbs),
		MapURLShell:       shellQuote(string(cfg.MapURL)),
		WorkspaceDirShell: shellQuote(wsAbs),
	}, nil
}

func render(asset string, view assetView) ([]byte, error) {
	body, err := assets.ReadFile(asset)
	if err != nil {
		return nil, err
	}
	tpl, err := template.New(filepath.Base(asset)).Option("missingkey=error").Parse(string(body))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", asset, err)
	}
	var out bytes.Buffer
	if err := tpl.Execute(&out, view); err != nil {
		return nil, fmt.Errorf("%s: %w", asset, err)
	}
	return out.Bytes(), nil
}

// displayPath is for prose and Config lines. Shell commands use the absolute shell-quoted
// path instead, so a quoted tilde is never passed to git or the atlas CLI.
func displayPath(home, path string) string {
	home = filepath.Clean(home)
	path = filepath.Clean(path)
	if path == home {
		return "~"
	}
	prefix := home + string(filepath.Separator)
	if strings.HasPrefix(path, prefix) {
		return "~" + string(filepath.Separator) + strings.TrimPrefix(path, prefix)
	}
	return path
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// ConfiguredValue reads the first backtick-quoted value from a line of an installed
// skill's Config section, returning "" when no exactly matching line exists.
func ConfiguredValue(body, prefix string) string {
	values := configuredValues(body, prefix)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func configuredValues(body, prefix string) []string {
	var values []string
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, prefix) && strings.HasSuffix(l, "`") {
			values = append(values, strings.TrimSuffix(strings.TrimPrefix(l, prefix), "`"))
		}
	}
	return values
}

// workspaceLine reads the Workspace name back from an installed skill's Config section.
func workspaceLine(body string) domain.WorkspaceName {
	for _, value := range configuredValues(body, "- Workspace: `") {
		if ws, err := domain.WorkspaceNameFrom(value); err == nil {
			return ws
		}
	}
	return ""
}

// workspaceFolderLine reads the exact Workspace folder back from an installed skill's Config.
func workspaceFolderLine(body string) string {
	return ConfiguredValue(body, "- Workspace folder: `")
}

func configuredWorkspaceDir(home, installed string, ws domain.WorkspaceName) string {
	p := workspaceFolderLine(installed)
	if p == "" {
		return domain.DefaultWorkspaceDir(home, ws)
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, strings.TrimPrefix(p, "~/"))
	}
	return p
}

// Rewire regenerates the atlas skill and command of every harness that already has them,
// pointing the Config at url — for example after a local Map is published to a remote.
// Harnesses without the skill are left alone; nothing is created. The Workspace folder already
// written in the skill is preserved, so a custom Map location is not reset to the default.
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
		view, err := newView(home, MapConfig{MapURL: url, Workspace: ws, WorkspaceDir: configuredWorkspaceDir(home, string(installed), ws)})
		if err != nil {
			return written, err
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
			body, err := render(asset, view)
			if err != nil {
				return written, err
			}
			if err := os.WriteFile(path, body, 0o644); err != nil {
				return written, fmt.Errorf("%s: %w", h.Name, err)
			}
			written = append(written, path)
		}
	}
	return written, nil
}
