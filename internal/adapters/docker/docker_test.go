package docker_test

import (
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/docker"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/testutil"
)

var prior = []domain.UnitFact{
	{UnitKey: "acme/r", DisplayName: "r", Kind: domain.Library, Provenance: domain.Extracted, Source: domain.Source{Repository: "acme/r"}},
	{UnitKey: "acme/r/tool", Path: "tool", DisplayName: "tool", Kind: domain.Tool, Provenance: domain.Extracted, Source: domain.Source{Repository: "acme/r"}},
}

func TestDockerfileMakesUnitAServiceWithShallowDeployment(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/r", Rev: "abc", Tree: map[string]string{
		"Dockerfile": "FROM scratch\nEXPOSE 8080\n", "tool/main.go": "", "docs/Dockerfile.dev": "FROM scratch\n",
	}}
	got, err := docker.Extractor{}.Extract(v, prior)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	f := got[0]
	if f.UnitKey != "acme/r" || f.Kind != domain.Service || f.Provenance != domain.Extracted || len(f.Deployments) != 1 ||
		f.Deployments[0].Tool != "Docker" || f.Deployments[0].Unit != "acme/r" || f.Deployments[0].Source.Location != "Dockerfile" {
		t.Fatalf("%+v", f)
	}
}

func TestNoUnitMeansNoFact(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/other", Tree: map[string]string{"Dockerfile": ""}}
	if got, _ := (docker.Extractor{}).Extract(v, prior); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestComposeNamesSharedTopicsAndDataStoresOfEachBuiltUnit(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/r", Rev: "abc", Tree: map[string]string{"deploy/docker-compose.yml": `
services:
  api:
    build: ../
    depends_on: [db, bus]
  tool:
    build: {context: ../tool}
    depends_on:
      db: {condition: service_started}
  db: {image: "docker.io/library/postgres:16"}
  bus: {image: "redpandadata/redpanda"}
  web: {image: nginx}
`}}
	got, err := docker.Extractor{}.Extract(v, prior)
	if err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	d := got[0].Deployments[0]
	if got[0].UnitKey != "acme/r" || d.Tool != "Docker Compose" || !reflect.DeepEqual(d.DataStores, []string{"db"}) ||
		!reflect.DeepEqual(d.Topics, []string{"bus"}) || !d.BrokerLevel || d.Source.Location != "deploy/docker-compose.yml" {
		t.Fatalf("%+v", got[0])
	}
	if got[1].UnitKey != "acme/r/tool" || !reflect.DeepEqual(got[1].Deployments[0].DataStores, []string{"db"}) || got[1].Deployments[0].Topics != nil || got[1].Deployments[0].BrokerLevel {
		t.Fatalf("%+v", got[1])
	}
}
