package httpuse_test

import (
	"strings"
	"testing"

	"github.com/apoema/atlas/internal/adapters/httpuse"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/ports"
)

func TestRecordsNamesNeverValues(t *testing.T) {
	v := ports.FileTree{Repo: "acme/orders", Rev: "abc", Tree: map[string]string{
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
