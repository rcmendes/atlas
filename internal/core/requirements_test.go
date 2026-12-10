package core_test

import (
	"regexp"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

func TestAttachRequirementsMarksMixedCitations(t *testing.T) {
	re := regexp.MustCompile(`REQ-[0-9]+`)
	units := []core.MapUnit{{Key: "acme/r", Repository: "acme/r", Path: "src"}}
	commits := map[domain.RepositoryName][]domain.Commit{
		"acme/r": {
			{SHA: "c1", Message: "REQ-1 direct", Files: []string{"src/a.go"}},
			{SHA: "m1", Message: "REQ-1 via pr", Files: []string{"src/a.go"}, PR: 7},
			{SHA: "m2", Message: "REQ-2 via pr", Files: []string{"src/a.go"}, PR: 8},
			{SHA: "c2", Message: "REQ-3 direct", Files: []string{"src/a.go"}},
		},
	}
	core.AttachRequirements(units, commits, re)
	got := map[domain.RequirementID]domain.RequirementEntry{}
	for _, e := range units[0].Requirements {
		got[e.ID] = e
	}
	mixed := got["REQ-1"]
	if mixed.Source != domain.MixedSource || len(mixed.Commits) != 2 || len(mixed.PullRequests) != 1 || mixed.PullRequests[0] != 7 {
		t.Fatalf("REQ-1: %+v", mixed)
	}
	if e := got["REQ-2"]; e.Source != domain.PullRequestSource || len(e.PullRequests) != 1 {
		t.Fatalf("REQ-2: %+v", e)
	}
	if e := got["REQ-3"]; e.Source != domain.CommitSource || len(e.Commits) != 1 {
		t.Fatalf("REQ-3: %+v", e)
	}
}
