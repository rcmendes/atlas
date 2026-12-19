// Package entrypoints finds where control enters a Unit from its manifests: Cargo binaries, Go cmd/*/main.go,
// npm bin/main/start, Dockerfile ENTRYPOINT/CMD and Dart/Flutter main.
package entrypoints

import (
	"encoding/json"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// Extractor emits only entry points a manifest states outright (Extracted); it never reads code.
// shortcut: entry points attach to the Unit, never to a Component (workspace member crates), and HTTP routes
// are left to OpenAPI; add per-member and framework-route detection when Discovery needs it.
type Extractor struct{}

func (Extractor) Name() string       { return "entrypoints" }
func (Extractor) Stage() ports.Stage { return ports.Surface }

var (
	goMainRe   = regexp.MustCompile(`(?:^|/)cmd/([^/]+)/main\.go$`)
	dockerRe   = regexp.MustCompile(`(?mi)^\s*(ENTRYPOINT|CMD)\s+(.+)$`)
	dockerTokn = regexp.MustCompile(`^\s*\[?\s*"?([^"\s,\]]+)`)
)

func (Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	byUnit := map[domain.UnitKey]*domain.UnitFact{}
	seen := map[string]bool{}
	add := func(file string, kind domain.EntryPointKind, name string) {
		unit, ok := ports.UnitOf(prior, v.Name(), file)
		if !ok || name == "" || seen[string(unit.UnitKey)+"/"+string(kind)+"/"+name] {
			return
		}
		seen[string(unit.UnitKey)+"/"+string(kind)+"/"+name] = true
		src := ports.Source(v, "entrypoints", file)
		f := byUnit[unit.UnitKey]
		if f == nil {
			f = &domain.UnitFact{UnitKey: unit.UnitKey, Path: unit.Path, DisplayName: unit.DisplayName, Kind: unit.Kind, Provenance: domain.Extracted, Source: src}
			byUnit[unit.UnitKey] = f
		}
		f.EntryPoints = append(f.EntryPoints, domain.EntryPoint{Kind: kind, Name: name, Source: src})
	}
	// Only manifests are read, and existence is answered from the file list, so a large tree costs no reads.
	files := v.Files()
	listed := make(map[string]bool, len(files))
	for _, f := range files {
		listed[f] = true
	}
	has := func(p string) bool { return listed[p] }
	for _, file := range files {
		dir, base := path.Dir(file), path.Base(file)
		if dir == "." {
			dir = ""
		}
		read := func() []byte { raw, _ := v.Read(file); return raw }
		switch {
		case base == "Cargo.toml":
			var m struct {
				Package struct{ Name string }
				Bin     []struct{ Name string }
			}
			if toml.Unmarshal(read(), &m) != nil {
				continue
			}
			if has(path.Join(dir, "src/main.rs")) {
				add(file, domain.CommandEntry, m.Package.Name)
			}
			for _, b := range m.Bin {
				add(file, domain.CommandEntry, b.Name)
			}
		case strings.HasSuffix(file, ".rs") && path.Base(dir) == "bin" && path.Base(path.Dir(dir)) == "src":
			add(file, domain.CommandEntry, strings.TrimSuffix(base, ".rs"))
		case base == "main.go" && dir == "":
			if u, ok := ports.UnitOf(prior, v.Name(), file); ok {
				add(file, domain.CommandEntry, path.Base(u.DisplayName))
			}
		case goMainRe.MatchString(file):
			add(file, domain.CommandEntry, goMainRe.FindStringSubmatch(file)[1])
		case base == "package.json":
			var m struct {
				Name    string
				Main    string
				Bin     json.RawMessage
				Scripts map[string]string
			}
			if json.Unmarshal(read(), &m) != nil {
				continue
			}
			var one string
			var many map[string]string
			if json.Unmarshal(m.Bin, &one) == nil && one != "" {
				add(file, domain.CommandEntry, m.Name)
			} else if json.Unmarshal(m.Bin, &many) == nil {
				for n := range many {
					add(file, domain.CommandEntry, n)
				}
			}
			add(file, domain.ExportedAPIEntry, m.Main)
			if _, ok := m.Scripts["start"]; ok {
				add(file, domain.CommandEntry, "npm start")
			}
		case ports.IsDockerfile(file):
			// ENTRYPOINT wins over CMD (then CMD is only its arguments). Only the executable is kept, never its arguments.
			var entry, cmd string
			for _, m := range dockerRe.FindAllStringSubmatch(string(read()), -1) {
				if t := dockerTokn.FindStringSubmatch(m[2]); t != nil {
					if strings.EqualFold(m[1], "ENTRYPOINT") {
						entry = t[1]
					} else {
						cmd = t[1]
					}
				}
			}
			add(file, domain.CommandEntry, map[bool]string{true: entry, false: cmd}[entry != ""])
		case base == "main.dart" && path.Base(dir) == "lib" && has(path.Join(path.Dir(dir), "pubspec.yaml")):
			add(file, domain.CommandEntry, "main")
		case strings.HasSuffix(file, ".dart") && path.Base(dir) == "bin" && has(path.Join(path.Dir(dir), "pubspec.yaml")):
			add(file, domain.CommandEntry, strings.TrimSuffix(base, ".dart"))
		}
	}
	keys := make([]domain.UnitKey, 0, len(byUnit))
	for k := range byUnit {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	out := make([]domain.UnitFact, 0, len(keys))
	for _, k := range keys {
		f := byUnit[k]
		sort.Slice(f.EntryPoints, func(i, j int) bool { return f.EntryPoints[i].Name < f.EntryPoints[j].Name })
		out = append(out, *f)
	}
	return out, nil
}
