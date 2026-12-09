package openapi

import (
	"net/url"
	"path"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

// Extractor reads OpenAPI/Swagger documents: each one is an HTTP Interface provided by the Unit that holds it.
type Extractor struct{}

func (Extractor) Name() string       { return "openapi" }
func (Extractor) Stage() ports.Stage { return ports.Surface }

type doc struct {
	OpenAPI string `yaml:"openapi"`
	Swagger string `yaml:"swagger"`
	Host    string `yaml:"host"`
	Info    struct {
		Title string `yaml:"title"`
	} `yaml:"info"`
	Servers []struct {
		URL string `yaml:"url"`
	} `yaml:"servers"`
}

// IsDocFile says whether a path is named like an OpenAPI document.
func IsDocFile(file string) bool {
	b := strings.ToLower(path.Base(file))
	for _, stem := range []string{"openapi", "swagger"} {
		for _, ext := range []string{".yaml", ".yml", ".json"} {
			if b == stem+ext {
				return true
			}
		}
	}
	return false
}

func (Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	var out []domain.UnitFact
	for _, file := range v.Files() {
		if !IsDocFile(file) {
			continue
		}
		unit, ok := ports.UnitOf(prior, v.Name(), file)
		raw, _ := v.Read(file)
		var d doc
		if !ok || yaml.Unmarshal(raw, &d) != nil || (d.OpenAPI == "" && d.Swagger == "") {
			continue // not a valid document, or outside any Unit
		}
		src := domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "openapi", Location: file}
		name := strings.TrimSpace(d.Info.Title)
		if name == "" {
			name = unit.DisplayName
		}
		raws := []string{d.Host}
		for _, s := range d.Servers {
			raws = append(raws, s.URL)
		}
		var hosts []domain.Host
		for _, r := range raws {
			if h, err := hostOf(r); err == nil {
				hosts = append(hosts, h)
			}
		}
		out = append(out, domain.UnitFact{
			UnitKey: unit.UnitKey, Path: unit.Path, DisplayName: unit.DisplayName, Kind: unit.Kind,
			Provenance: domain.Extracted, Source: src,
			Provides: []domain.Interface{{Kind: domain.HTTP, Name: name, BaseHosts: hosts, Provenance: domain.Extracted, Source: src}},
		})
	}
	return out, nil
}

// hostOf takes a server URL or bare host; relative and templated servers have no usable host.
func hostOf(s string) (domain.Host, error) {
	if !strings.Contains(s, "://") {
		s = "//" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", err
	}
	return domain.HostFrom(u.Hostname())
}
