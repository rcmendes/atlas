package docker

import (
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// Extractor reads Dockerfiles: one beside a Unit makes it a Service and records a shallow Deployment (tool and Unit only).
type Extractor struct{}

func (Extractor) Name() string       { return "dockerfile" }
func (Extractor) Stage() ports.Stage { return ports.Deployment }

// infra service images: a compose service running one of these is a data store or a message broker (Topics).
var (
	dataStoreImages = []string{"postgres", "mysql", "mariadb", "mongo", "redis", "valkey", "memcached", "cassandra", "clickhouse", "elasticsearch", "opensearch", "neo4j", "cockroach"}
	brokerImages    = []string{"kafka", "redpanda", "rabbitmq", "nats", "pulsar", "mosquitto", "activemq"}
)

func imageIs(image string, names []string) bool {
	base := path.Base(strings.SplitN(image, ":", 2)[0])
	for _, n := range names {
		if strings.Contains(base, n) {
			return true
		}
	}
	return false
}

func isCompose(file string) bool {
	b := path.Base(file)
	ext := path.Ext(b)
	stem := strings.TrimSuffix(b, ext)
	return (ext == ".yml" || ext == ".yaml") && (stem == "compose" || strings.HasPrefix(stem, "docker-compose"))
}

// compose reads one compose file: each service built from a Unit's folder gets a Deployment naming the data store and
// Topic services it depends on. shortcut: only depends_on/links are followed, not env-var host references, and an image-only service maps to no Unit.
func compose(v ports.RepositoryView, file string, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	raw, _ := v.Read(file)
	var doc struct {
		Services map[string]struct {
			Image     string    `yaml:"image"`
			Build     yaml.Node `yaml:"build"`
			DependsOn yaml.Node `yaml:"depends_on"`
			Links     []string  `yaml:"links"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, nil // an unparsable compose file is not worth failing the scan; the Dockerfile signal still applies
	}
	names := make([]string, 0, len(doc.Services))
	for n := range doc.Services {
		names = append(names, n)
	}
	sort.Strings(names)
	src := ports.Source(v, "dockerfile", file)
	byUnit := map[domain.UnitKey]*domain.UnitFact{}
	var order []domain.UnitKey
	for _, n := range names {
		s := doc.Services[n]
		ctx := ""
		switch s.Build.Kind {
		case yaml.ScalarNode:
			ctx = s.Build.Value
		case yaml.MappingNode:
			for i := 0; i+1 < len(s.Build.Content); i += 2 {
				if s.Build.Content[i].Value == "context" {
					ctx = s.Build.Content[i+1].Value
				}
			}
		}
		if ctx == "" {
			continue
		}
		unit, ok := ports.UnitOf(prior, v.Name(), path.Join(path.Dir(file), ctx, "_"))
		if !ok {
			continue
		}
		deps := append([]string{}, s.Links...)
		switch s.DependsOn.Kind {
		case yaml.SequenceNode:
			for _, c := range s.DependsOn.Content {
				deps = append(deps, c.Value)
			}
		case yaml.MappingNode:
			for i := 0; i < len(s.DependsOn.Content); i += 2 {
				deps = append(deps, s.DependsOn.Content[i].Value)
			}
		}
		d := domain.Deployment{Tool: "Docker Compose", Unit: unit.UnitKey, Source: src}
		sort.Strings(deps)
		for _, dep := range deps {
			dep, _, _ = strings.Cut(dep, ":") // links may be "service:alias"
			switch img := doc.Services[dep].Image; {
			case imageIs(img, dataStoreImages):
				d.DataStores = append(d.DataStores, dep)
			case imageIs(img, brokerImages):
				d.Topics = append(d.Topics, dep)
			}
		}
		f := byUnit[unit.UnitKey]
		if f == nil {
			f = &domain.UnitFact{UnitKey: unit.UnitKey, Path: unit.Path, DisplayName: unit.DisplayName, Provenance: domain.Extracted, Source: src}
			byUnit[unit.UnitKey] = f
			order = append(order, unit.UnitKey)
		}
		f.Deployments = append(f.Deployments, d)
	}
	var out []domain.UnitFact
	for _, k := range order {
		out = append(out, *byUnit[k])
	}
	return out, nil
}

func (Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	var out []domain.UnitFact
	seen := map[domain.UnitKey]bool{}
	for _, file := range v.Files() {
		if isCompose(file) && !ports.Vendored(file) {
			fs, _ := compose(v, file, prior)
			out = append(out, fs...)
			continue
		}
		if !ports.IsDockerfile(file) {
			continue
		}
		unit, ok := ports.UnitOf(prior, v.Name(), file)
		if !ok || seen[unit.UnitKey] {
			continue
		}
		seen[unit.UnitKey] = true
		src := ports.Source(v, "dockerfile", file)
		out = append(out, domain.UnitFact{
			UnitKey: unit.UnitKey, Path: unit.Path, DisplayName: unit.DisplayName, Kind: domain.Service,
			Provenance: domain.Extracted, Source: src,
			Deployments: []domain.Deployment{{Tool: "Docker", Unit: unit.UnitKey, Source: src}},
		})
	}
	return out, nil
}
