package httpuse_test

import (
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/httpuse"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/testutil"
)

func TestRecordsNamesNeverValues(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/orders", Rev: "abc", Tree: map[string]string{
		"deploy.yaml": "env:\n  - name: BILLING_SERVICE_URL\n  - name: API_KEY\n",
		"src/main.rs": `let u = "https://user:pw@payments-svc:8443/x"; let l = "http://localhost:1";`,
		"README.md":   "http://ignored/",
	}}
	prior := []domain.UnitFact{{UnitKey: "acme/orders", DisplayName: "orders", Source: domain.Source{Repository: "acme/orders"}}}
	got, err := httpuse.Extractor{}.Extract(v, prior)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	var names []string
	for _, u := range got[0].Uses {
		names = append(names, string(u.Kind)+":"+u.Name)
	}
	if strings.Join(names, ",") != "env-var:BILLING_SERVICE_URL,host:payments-svc" {
		t.Fatal(names)
	}
}

func TestInfraEnvVarsAreNotServiceUses(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/orders", Rev: "abc", Tree: map[string]string{
		"deploy.yaml": "env:\n  - name: DATABASE_URL\n  - name: OTEL_EXPORTER_OTLP_TRACES_ENDPOINT\n" +
			"  - name: AUTH_JWKS_URL\n  - name: BILLING_SERVICE_URL\n  - name: REDIS_URL\n",
	}}
	prior := []domain.UnitFact{{UnitKey: "acme/orders", DisplayName: "orders", Source: domain.Source{Repository: "acme/orders"}}}
	got, err := httpuse.Extractor{}.Extract(v, prior)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	var names []string
	for _, u := range got[0].Uses {
		names = append(names, string(u.Kind)+":"+u.Name)
	}
	want := "env-var:BILLING_SERVICE_URL,infra-var:AUTH_JWKS_URL,infra-var:DATABASE_URL," +
		"infra-var:OTEL_EXPORTER_OTLP_TRACES_ENDPOINT,infra-var:REDIS_URL"
	if strings.Join(names, ",") != want {
		t.Fatal(names)
	}
}
