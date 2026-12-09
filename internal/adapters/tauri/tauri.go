package tauri

import (
	"encoding/json"
	"path"
	"strings"

	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

// Extractor reads tauri.conf.json: the Unit holding it is a desktop App, and a frontend build output inside
// another Unit of the same Repository gives a Bundles Relationship to that Unit.
// shortcut: tauri.conf.json only (no .json5/Tauri.toml) and same-Repository frontends; extend when a project needs it.
type Extractor struct{}

func (Extractor) Name() string       { return "tauri" }
func (Extractor) Stage() ports.Stage { return ports.Surface }

type conf struct {
	Build struct {
		FrontendDist string `json:"frontendDist"` // Tauri 2
		DistDir      string `json:"distDir"`      // Tauri 1
	} `json:"build"`
}

func (Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	var out []domain.UnitFact
	for _, file := range v.Files() {
		if path.Base(file) != "tauri.conf.json" {
			continue
		}
		app, ok := ports.UnitOf(prior, v.Name(), file)
		raw, _ := v.Read(file)
		var c conf
		if !ok || json.Unmarshal(raw, &c) != nil {
			continue
		}
		src := domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "tauri", Location: file}
		f := domain.UnitFact{
			UnitKey: app.UnitKey, Path: app.Path, DisplayName: app.DisplayName, Kind: domain.App,
			Provenance: domain.Extracted, Source: src,
		}
		dist := c.Build.FrontendDist
		if dist == "" {
			dist = c.Build.DistDir
		}
		if dist != "" && !strings.Contains(dist, "://") {
			target := path.Join(path.Dir(file), dist)
			if !strings.HasPrefix(target, "..") {
				if web, ok := ports.UnitOf(prior, v.Name(), target+"/index.html"); ok && web.UnitKey != app.UnitKey {
					f.Bundles = []domain.Bundle{{To: web.UnitKey, Source: src}}
				}
			}
		}
		out = append(out, f)
	}
	return out, nil
}
