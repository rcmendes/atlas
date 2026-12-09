package mapwriter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/apoema/atlas/internal/core"
	"github.com/apoema/atlas/internal/domain"
)

type Repository struct {
	Name          domain.RepositoryName `json:"name"`
	DefaultBranch string                `json:"defaultBranch"`
	SHA           string                `json:"sha"`
}

// UnitFile is the page name of a Unit: its key with / replaced by __.
func UnitFile(k domain.UnitKey) string { return strings.ReplaceAll(string(k), "/", "__") + ".md" }

// Write puts map.json, INDEX.md and units/<unit>.md into dir. Output is deterministic (no timestamps).
func Write(dir string, repos []Repository, units []core.MapUnit) error {
	if err := os.MkdirAll(filepath.Join(dir, "units"), 0o755); err != nil {
		return err
	}
	if repos == nil {
		repos = []Repository{}
	}
	if units == nil {
		units = []core.MapUnit{}
	}
	js, err := json.MarshalIndent(map[string]any{"repositories": repos, "units": units}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "map.json"), append(js, '\n'), 0o644); err != nil {
		return err
	}
	var idx strings.Builder
	idx.WriteString("# Map index\n\n")
	for _, u := range units {
		fmt.Fprintf(&idx, "- [%s](units/%s) (%s) - %s\n", u.DisplayName, UnitFile(u.Key), u.Kind, u.Repository)
	}
	if err := os.WriteFile(filepath.Join(dir, "INDEX.md"), []byte(idx.String()), 0o644); err != nil {
		return err
	}
	for _, u := range units {
		var b strings.Builder
		fmt.Fprintf(&b, "# %s\n\n- Key: `%s`\n- Kind: %s\n- Repository: %s\n\n## Facts\n\n", u.DisplayName, u.Key, u.Kind, u.Repository)
		for _, f := range u.Facts {
			fmt.Fprintf(&b, "- %s: unit `%s` from %s (%s) at %s@%s\n", f.Provenance, f.DisplayName, f.Source.Extractor, f.Source.Location, f.Source.Repository, f.Source.SHA)
		}
		section := func(title string, n int, line func(i int) string) {
			if n == 0 {
				return
			}
			fmt.Fprintf(&b, "\n## %s\n\n", title)
			for i := 0; i < n; i++ {
				b.WriteString("- " + line(i) + "\n")
			}
		}
		section("Components", len(u.Components), func(i int) string {
			return fmt.Sprintf("`%s` (%s)", u.Components[i].Key, u.Components[i].DisplayName)
		})
		section("Interfaces", len(u.Interfaces), func(i int) string {
			return fmt.Sprintf("%s %s (%s)", u.Interfaces[i].Kind, u.Interfaces[i].Name, u.Interfaces[i].Source.Location)
		})
		section("Calls", len(u.Calls), func(i int) string {
			return fmt.Sprintf("`%s` via `%s` (%s)", u.Calls[i].To, u.Calls[i].Via, u.Calls[i].Provenance)
		})
		section("Depends on", len(u.DependsOn), func(i int) string {
			return fmt.Sprintf("`%s` pin `%s`", u.DependsOn[i].To, u.DependsOn[i].Pin)
		})
		section("External libraries", len(u.ExternalLibraries), func(i int) string {
			return fmt.Sprintf("%s `%s`", u.ExternalLibraries[i].Name, u.ExternalLibraries[i].Pin)
		})
		section("Unresolved uses", len(u.UnresolvedUses), func(i int) string {
			return fmt.Sprintf("%s `%s`", u.UnresolvedUses[i].Name, u.UnresolvedUses[i].Pin)
		})
		if err := os.WriteFile(filepath.Join(dir, "units", UnitFile(u.Key)), []byte(b.String()), 0o644); err != nil {
			return err
		}
	}
	return nil
}
