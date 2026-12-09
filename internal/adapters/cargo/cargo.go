package cargo

import (
	"fmt"
	"path"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

// Extractor reads Cargo.toml files. shortcut: one Unit per [package]; workspace members become Components in a later ticket.
type Extractor struct{}

func (Extractor) Name() string       { return "cargo" }
func (Extractor) Stage() ports.Stage { return ports.Structure }

func (Extractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	var facts []domain.UnitFact
	for _, file := range v.Files() {
		if path.Base(file) != "Cargo.toml" {
			continue
		}
		raw, _ := v.Read(file)
		var m struct {
			Package struct{ Name string } `toml:"package"`
		}
		if err := toml.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if m.Package.Name == "" {
			continue
		}
		dir := strings.TrimSuffix(path.Dir(file), ".")
		key, err := domain.UnitKeyOf(v.Name(), dir)
		if err != nil {
			return nil, err
		}
		kind := domain.Library
		if _, ok := v.Read(path.Join(dir, "src/main.rs")); ok {
			kind = domain.Tool
		}
		facts = append(facts, domain.UnitFact{
			UnitKey: key, Path: dir, DisplayName: m.Package.Name, Kind: kind, Provenance: domain.Extracted,
			Source: domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "cargo", Location: file},
		})
	}
	return facts, nil
}
