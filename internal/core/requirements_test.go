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

func TestLinkRequirementsEscapesTheID(t *testing.T) {
	units := []core.MapUnit{{Requirements: []domain.RequirementEntry{{ID: "PAY-1"}, {ID: "A B/C?&"}}, Components: []domain.Component{{Requirements: []domain.RequirementEntry{{ID: "PAY-1"}}}}}}
	core.LinkRequirements(units, "https://tracker.example/browse/{id}")
	if u := units[0].Requirements[0].URL; u != "https://tracker.example/browse/PAY-1" {
		t.Fatal(u)
	}
	if u := units[0].Requirements[1].URL; u != "https://tracker.example/browse/A%20B%2FC%3F%26" {
		t.Fatal(u)
	}
	if u := units[0].Components[0].Requirements[0].URL; u != "https://tracker.example/browse/PAY-1" {
		t.Fatal(u)
	}
	units = []core.MapUnit{{Requirements: []domain.RequirementEntry{{ID: "PAY-1"}}}}
	core.LinkRequirements(units, "")
	if units[0].Requirements[0].URL != "" {
		t.Fatal("no template must leave plain IDs")
	}
}

func TestAttachRequirementsHintsTheFirstCitingPullRequest(t *testing.T) {
	re := regexp.MustCompile(`REQ-[0-9]+`)
	units := []core.MapUnit{{Key: "acme/r", Repository: "acme/r", Path: "src"}}
	commits := map[domain.RepositoryName][]domain.Commit{"acme/r": {
		{SHA: "m2", Message: "REQ-1 later", Files: []string{"src/a.go"}, PR: 9, PRTitle: "Later change"},
		{SHA: "m1", Message: "REQ-1 first", Files: []string{"src/a.go"}, PR: 7, PRTitle: "First change"},
		{SHA: "c1", Message: "REQ-2 direct", Files: []string{"src/a.go"}},
	}}
	core.AttachRequirements(units, commits, re)
	got := map[domain.RequirementID]string{}
	for _, e := range units[0].Requirements {
		got[e.ID] = e.Hint
	}
	if got["REQ-1"] != "First change" || got["REQ-2"] != "" {
		t.Fatalf("hints: %v", got)
	}
}
