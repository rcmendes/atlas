package scan_test

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/runjournal"
	"github.com/rcmendes/atlas/internal/scan"
)

// brokenExtractor fails for one Repository and adds a fact for every other.
type brokenExtractor struct{ failFor domain.RepositoryName }

func (brokenExtractor) Name() string       { return "broken" }
func (brokenExtractor) Stage() ports.Stage { return 0 }
func (b brokenExtractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	if v.Name() == b.failFor {
		return nil, errors.New("manifest is not valid")
	}
	return []domain.UnitFact{{UnitKey: domain.UnitKey(v.Name()), Source: ports.Source(v, "broken", "f")}}, nil
}

// A permanent failure of one Repository (a Descriptor that cannot be read, an Extractor error, no commit
// history) fails that Work item only: the others finish, the Map stays unchanged and the scan lists the failure.
func TestAPermanentFailureOfOneRepositoryFailsItsWorkItemAndScansTheRest(t *testing.T) {
	cases := []struct {
		name    string
		breakIt func(t *testing.T, d *scan.Deps)
		reason  string
	}{
		{"an Extractor error", func(t *testing.T, d *scan.Deps) {
			d.Extractors = func([]domain.ConventionRule) []ports.Extractor {
				return []ports.Extractor{brokenExtractor{failFor: repoName(t, "acme/b")}}
			}
		}, "acme/b: broken: manifest is not valid"},
		{"a Descriptor that cannot be read", func(t *testing.T, d *scan.Deps) {
			d.ReadDescriptor = func(v ports.RepositoryView) (ports.Descriptor, error) {
				if v.Name() == "acme/b" {
					return ports.Descriptor{}, errors.New("descriptor is not valid YAML")
				}
				return ports.Descriptor{}, nil
			}
		}, "acme/b: descriptor is not valid YAML"},
		{"no commit history to read", func(t *testing.T, d *scan.Deps) {
			names := []domain.RepositoryName{repoName(t, "acme/a"), repoName(t, "acme/b"), repoName(t, "acme/c")}
			d.LoadWorkspace = func(string) (core.Workspace, error) {
				return core.Workspace{Repositories: names, RequirementPattern: regexp.MustCompile(`ATL-\d+`)}, nil
			}
			d.PullRequests = func(domain.RepositoryName, string, string) ([]ports.PullRequest, string, error) { return nil, "", nil }
			open := d.OpenRepository
			d.OpenRepository = func(dir string, n domain.RepositoryName, ex []string) (ports.RepositoryView, error) {
				v, err := open(dir, n, ex)
				if n == "acme/b" || err != nil {
					return v, err
				}
				return historied{v}, nil
			}
		}, "acme/b: /"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, root, ws, journal, writes := journalFixture(t, []string{"acme/a", "acme/b", "acme/c"})
			c.breakIt(t, &d)
			summary, err := runSerial(root, ws, d)
			if err == nil || !strings.Contains(err.Error(), c.reason) || !strings.Contains(err.Error(), "Map left unchanged") {
				t.Fatalf("scan error = %v, want it to list %q and say the Map is left unchanged", err, c.reason)
			}
			if len(*writes) != 0 {
				t.Errorf("Map written %d times, want the Map left unchanged", len(*writes))
			}
			if len(summary.Repositories) != 3 {
				t.Fatalf("Summary.Repositories = %d rows, want 3 (the scan finished)", len(summary.Repositories))
			}
			if len(summary.Repositories[1].Warnings) == 0 {
				t.Errorf("Summary row of acme/b has no warning, want the failure")
			}
			items := readJournal(t, journal)
			for _, n := range []string{"acme/a", "acme/c"} {
				if items[n].Status != runjournal.Done {
					t.Errorf("Work item %s = %+v, want done: the other Repositories were scanned", n, items[n])
				}
			}
			if b := items["acme/b"]; b.Status != runjournal.Failed || b.Attempts != 1 || b.Reason == "" {
				t.Errorf("Work item acme/b = %+v, want failed after 1 attempt with a reason", b)
			}
		})
	}
}

// historied is a view that can list commits; the fixture's plain view cannot, so a scan that reads Requirement
// history fails for it.
type historied struct{ ports.RepositoryView }

func (historied) Commits() ([]domain.Commit, error) { return nil, nil }
