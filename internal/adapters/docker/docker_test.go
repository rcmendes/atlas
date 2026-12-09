package docker_test

import (
	"testing"

	"github.com/apoema/atlas/internal/adapters/docker"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/testutil"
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
