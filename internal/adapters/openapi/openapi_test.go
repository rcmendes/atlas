package openapi_test

import (
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/openapi"
	"github.com/rcmendes/atlas/internal/domain"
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
