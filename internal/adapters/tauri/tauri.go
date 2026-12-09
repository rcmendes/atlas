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
		raw, _ := v.Read(file)
		var c conf
		if json.Unmarshal(raw, &c) != nil {
			continue
		}
		src := domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "tauri", Location: file}
		app, ok := ports.UnitOf(prior, v.Name(), file)
		if !ok {
			// No manifest claimed the app (a Tauri frontend wrapper package.json is not a Unit):
			// the conf itself states the App at the app root, the folder holding src-tauri/.
			var err error
			if app, err = appUnit(v, file, src); err != nil {
				return nil, err
			}
		}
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

// appUnit builds the App Unit a tauri.conf.json stands for when no earlier-stage Unit holds it: the app root is
// the folder holding src-tauri/, or the conf's own folder. Its Display name comes from a package.json there.
func appUnit(v ports.RepositoryView, file string, src domain.Source) (domain.UnitFact, error) {
	dir := path.Dir(file)
	if path.Base(dir) == "src-tauri" {
		dir = path.Dir(dir)
	}
	if dir == "." {
		dir = ""
	}
	name := ""
	if raw, ok := v.Read(path.Join(dir, "package.json")); ok {
		var m struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &m) == nil {
			name = m.Name
		}
	}
	if name == "" {
		name = path.Base(dir)
		if dir == "" {
			name = v.Name().Folder()
		}
	}
	key, err := domain.UnitKeyOf(v.Name(), dir)
	if err != nil {
		return domain.UnitFact{}, err
	}
	return domain.UnitFact{
		UnitKey: key, Path: dir, DisplayName: name, Kind: domain.App,
		Provenance: domain.Extracted, Source: src,
	}, nil
}
