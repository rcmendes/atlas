package httpuse

import (
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

// Extractor finds how a Unit refers to HTTP services: env var names that look like service URLs and base-URL hosts.
// shortcut: regex scan of text files, no per-language parsing; replace with real config/code readers if it is too noisy.
type Extractor struct{}

func (Extractor) Name() string       { return "httpuse" }
func (Extractor) Stage() ports.Stage { return ports.Surface }

var (
	envRe   = regexp.MustCompile(`\b[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)*_(?:URL|URI|HOST|ENDPOINT)\b`)
	hostRe  = regexp.MustCompile(`https?://(?:[^/\s@'"]*@)?([A-Za-z0-9._-]+)`)
	skip    = map[string]bool{"localhost": true, "127.0.0.1": true, "0.0.0.0": true}
	textExt = map[string]bool{".yaml": true, ".yml": true, ".json": true, ".toml": true, ".properties": true,
		".rs": true, ".go": true, ".ts": true, ".js": true, ".py": true, ".java": true, ".kt": true, ".sh": true}
)

// infraTokens are env var name segments that mark infrastructure or data-store configuration rather than a
// service-to-service endpoint: DATABASE_URL, OTEL_EXPORTER_OTLP_TRACES_ENDPOINT, AUTH_JWKS_URL.
// shortcut: a fixed vocabulary; extend it as new infra env vars show up in Unresolved uses.
var infraTokens = map[string]bool{
	"database": true, "db": true, "datastore": true, "postgres": true, "postgresql": true, "mysql": true,
	"mariadb": true, "mongo": true, "mongodb": true, "redis": true, "valkey": true, "memcached": true,
	"cassandra": true, "couchdb": true, "dynamodb": true, "firestore": true, "clickhouse": true,
	"influx": true, "influxdb": true, "neo4j": true, "elastic": true, "elasticsearch": true, "opensearch": true,
	"kafka": true, "rabbit": true, "rabbitmq": true, "amqp": true, "nats": true, "pulsar": true, "mqtt": true,
	"sns": true, "sqs": true, "pubsub": true, "jetstream": true,
	"s3": true, "gcs": true, "minio": true, "blob": true, "bucket": true, "storage": true,
	"otel": true, "opentelemetry": true, "jaeger": true, "zipkin": true, "prometheus": true, "grafana": true,
	"datadog": true, "newrelic": true, "signalfx": true, "sentry": true,
	"jwks": true, "oauth": true, "oidc": true, "saml": true, "ldap": true, "vault": true, "consul": true,
	"kms": true,
}

// isInfraEnvVar reports whether an env var name points at infrastructure or a data store: any of its
// underscore-separated segments is a known infra token.
func isInfraEnvVar(name string) bool {
	for _, seg := range strings.Split(strings.ToLower(name), "_") {
		if infraTokens[seg] {
			return true
		}
	}
	return false
}

func (Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	type key struct {
		unit domain.UnitKey
		kind domain.UseKind
		name string
	}
	seen := map[key]bool{}
	byUnit := map[domain.UnitKey]*domain.UnitFact{}
	var order []domain.UnitKey
	for _, file := range v.Files() {
		if !textExt[path.Ext(file)] || ports.IsOpenAPIDoc(file) || ports.Vendored(file) {
			continue
		}
		unit, ok := ports.UnitOf(prior, v.Name(), file)
		if !ok {
			continue
		}
		raw, _ := v.Read(file)
		add := func(kind domain.UseKind, name string) {
			k := key{unit.UnitKey, kind, name}
			if seen[k] {
				return
			}
			seen[k] = true
			f := byUnit[unit.UnitKey]
			if f == nil {
				f = &domain.UnitFact{UnitKey: unit.UnitKey, Path: unit.Path, DisplayName: unit.DisplayName, Kind: unit.Kind,
					Provenance: domain.Extracted, Source: domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "httpuse", Location: file}}
				byUnit[unit.UnitKey] = f
				order = append(order, unit.UnitKey)
			}
			f.Uses = append(f.Uses, domain.InterfaceUse{Kind: kind, Name: name,
				Source: domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: "httpuse", Location: file}})
		}
		for _, m := range envRe.FindAllString(string(raw), -1) {
			if n, err := domain.EnvVarNameFrom(m); err == nil {
				kind := domain.EnvVarUse
				if isInfraEnvVar(string(n)) {
					kind = domain.InfraVarUse
				}
				add(kind, string(n))
			}
		}
		for _, m := range hostRe.FindAllStringSubmatch(string(raw), -1) {
			if h, err := domain.HostFrom(m[1]); err == nil && !skip[string(h)] {
				add(domain.HostUse, string(h))
			}
		}
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	out := make([]domain.UnitFact, 0, len(order))
	for _, k := range order {
		sort.Slice(byUnit[k].Uses, func(i, j int) bool {
			a, b := byUnit[k].Uses[i], byUnit[k].Uses[j]
			return a.Kind+"/"+domain.UseKind(a.Name) < b.Kind+"/"+domain.UseKind(b.Name)
		})
		out = append(out, *byUnit[k])
	}
	return out, nil
}
