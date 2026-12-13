package openapi_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/openapi"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/testutil"
)

var prior = []domain.UnitFact{{
	UnitKey: "acme/billing", DisplayName: "billing", Kind: domain.Library, Provenance: domain.Extracted,
	Source: domain.Source{Repository: "acme/billing"},
}}

func TestOpenAPIFileYieldsProvidedHTTPInterface(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/billing", Rev: "abc", Tree: map[string]string{
		"openapi.yaml": "openapi: 3.0.0\ninfo:\n  title: Billing API\nservers:\n  - url: http://Billing-Service:8080/v1\n  - url: /relative\n",
	}}
	got, err := openapi.Extractor{}.Extract(v, prior)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	in := got[0].Provides
	if got[0].UnitKey != "acme/billing" || len(in) != 1 || in[0].Kind != domain.HTTP || in[0].Name != "Billing API" ||
		!reflect.DeepEqual(in[0].BaseHosts, []domain.Host{"billing-service"}) || in[0].Source.Location != "openapi.yaml" {
		t.Fatalf("%+v", got)
	}
}

func TestNonOpenAPIAndOrphanFilesAreIgnored(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/billing", Tree: map[string]string{"openapi.json": `{"name":"x"}`}}
	got, err := openapi.Extractor{}.Extract(v, prior)
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	v = testutil.FileTree{Repo: "acme/other", Tree: map[string]string{"swagger.json": `{"swagger":"2.0","host":"x"}`}}
	if got, _ := (openapi.Extractor{}).Extract(v, prior); len(got) != 0 {
		t.Fatal("unit of another repository used", got)
	}
}

const ops = `openapi: 3.0.0
info:
  title: Billing API
paths:
  /orders:
    get:
      summary: list
    post:
      summary: create
  /orders/{id}:
    parameters: []
    get:
      summary: one
`

func TestOperationsBecomeEntryPointsWithFileAndLine(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/billing", Rev: "abc", Tree: map[string]string{"api/openapi.yaml": ops}}
	p := []domain.UnitFact{{
		UnitKey: "acme/billing", DisplayName: "billing", Kind: domain.Service, Provenance: domain.Extracted,
		Source:     domain.Source{Repository: "acme/billing"},
		Components: []domain.Component{{Key: "acme/billing#api", Path: "api"}, {Key: "acme/billing#web", Path: "web"}},
	}}
	got, err := openapi.Extractor{}.Extract(v, p)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	type row struct {
		name string
		line int
	}
	var rows []row
	for _, e := range got[0].EntryPoints {
		if e.Kind != domain.OperationEntry || e.Component != "acme/billing#api" || e.Source.Location != "api/openapi.yaml" ||
			e.Interface == nil || e.Interface.Kind != domain.HTTP || e.Interface.Name != "Billing API" {
			t.Fatalf("%+v", e)
		}
		rows = append(rows, row{e.Name, e.Source.Line})
	}
	want := []row{{"GET /orders", 6}, {"POST /orders", 8}, {"GET /orders/{id}", 12}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("%v", rows)
	}
}

func TestMalformedContractIsSkippedWithAWarningNamingIt(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/billing", Tree: map[string]string{
		"a/openapi.yaml": "openapi: [unclosed\n  x: : :",
		"openapi.yaml":   ops,
	}}
	got, err := openapi.Extractor{}.Extract(v, prior)
	var w ports.Warnings
	if !errors.As(err, &w) || len(w) != 1 || !strings.Contains(w[0], "a/openapi.yaml") {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0].EntryPoints) != 3 {
		t.Fatalf("scan should go on: %+v", got)
	}
}

func TestVendoredOpenAPIIsSkipped(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/billing", Tree: map[string]string{"vendor/x/openapi.yaml": "openapi: 3.0.0\ninfo:\n  title: X\n"}}
	got, err := openapi.Extractor{}.Extract(ports.Filtered(v, nil), prior)
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}
