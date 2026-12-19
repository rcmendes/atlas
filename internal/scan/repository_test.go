package scan_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/retry"
	"github.com/rcmendes/atlas/internal/scan"
)

type view struct{ name domain.RepositoryName }

func (v view) Name() domain.RepositoryName { return v.name }
func (v view) SHA() string                 { return "sha-" + string(v.name) }
func (v view) DefaultBranch() string       { return "main" }
func (v view) Files() []string             { return nil }
func (v view) Read(string) ([]byte, bool)  { return nil, false }

// spy is an Extractor that records the prior facts it was given and adds one fact of its own.
type spy struct{ priors *[][]domain.UnitFact }

func (spy) Name() string       { return "spy" }
func (spy) Stage() ports.Stage { return 0 }
func (s spy) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	*s.priors = append(*s.priors, append([]domain.UnitFact(nil), prior...))
	return []domain.UnitFact{{UnitKey: domain.UnitKey(v.Name()), Source: ports.Source(v, "spy", "f")}}, nil
}

func repoName(t *testing.T, s string) domain.RepositoryName {
	t.Helper()
	n, err := domain.RepositoryNameFrom(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestScanRepositoryReturnsOneRepositorysFactsWithoutOthers(t *testing.T) {
	root := t.TempDir()
	a, b := repoName(t, "acme/alpha"), repoName(t, "acme/beta")
	for _, n := range []domain.RepositoryName{a, b} {
		if err := os.MkdirAll(filepath.Join(root, n.Folder()), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var priors [][]domain.UnitFact
	descriptorFact := func(v ports.RepositoryView) domain.UnitFact {
		return domain.UnitFact{UnitKey: domain.UnitKey(v.Name()), Source: ports.Source(v, "descriptor", "d")}
	}
	deps := scan.Deps{
		OpenRepository: func(dir string, n domain.RepositoryName, _ []string) (ports.RepositoryView, error) {
			return view{n}, nil
		},
		ReadDescriptor: func(v ports.RepositoryView) (ports.Descriptor, error) {
			return ports.Descriptor{Facts: []domain.UnitFact{descriptorFact(v)}}, nil
		},
		Extractors: func([]domain.ConventionRule) []ports.Extractor { return []ports.Extractor{spy{&priors}} },
	}
	cfg := core.Workspace{Repositories: []domain.RepositoryName{a, b}}
	in := scan.RepositoryInput{Root: root, WorkspaceDir: t.TempDir(), Config: cfg, Extractors: deps.Extractors(nil), Deps: deps, Log: slog.Default()}

	// Scan beta first, then alpha: alpha must not see beta's facts.
	if _, err := scan.ScanRepository(context.Background(), in, b); err != nil {
		t.Fatal(err)
	}
	got, err := scan.ScanRepository(context.Background(), in, a)
	if err != nil {
		t.Fatal(err)
	}

	if got.Repository == nil || got.Repository.Name != a || got.Repository.SHA != "sha-acme/alpha" {
		t.Fatalf("repository: %+v", got.Repository)
	}
	if len(got.Facts) != 2 || got.Facts[0].Source.Extractor != "descriptor" || got.Facts[1].Source.Extractor != "spy" {
		t.Fatalf("facts: %+v", got.Facts)
	}
	for _, f := range got.Facts {
		if f.Source.Repository != a {
			t.Errorf("fact of %s in the facts of %s", f.Source.Repository, a)
		}
	}
	last := priors[len(priors)-1]
	if len(last) != 1 || last[0].Source.Repository != a {
		t.Errorf("extractor saw prior facts %+v, want only the descriptor fact of %s", last, a)
	}
	if got.Summary.Name != a {
		t.Errorf("summary row: %+v", got.Summary)
	}
}

// closingView counts how often the scan closes it.
type closingView struct {
	view
	closes *int
}

func (v closingView) Close() error { *v.closes++; return nil }

func TestScanRepositoryClosesTheViewItOpenedOnSuccessAndOnFailure(t *testing.T) {
	root := t.TempDir()
	n := repoName(t, "acme/alpha")
	if err := os.MkdirAll(filepath.Join(root, n.Folder()), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		descErr error
	}{{"success", nil}, {"descriptor fails", os.ErrPermission}} {
		t.Run(tc.name, func(t *testing.T) {
			closes := 0
			deps := scan.Deps{
				OpenRepository: func(string, domain.RepositoryName, []string) (ports.RepositoryView, error) {
					return closingView{view{n}, &closes}, nil
				},
				ReadDescriptor: func(ports.RepositoryView) (ports.Descriptor, error) { return ports.Descriptor{}, tc.descErr },
			}
			cfg := core.Workspace{Repositories: []domain.RepositoryName{n}}
			in := scan.RepositoryInput{Root: root, WorkspaceDir: t.TempDir(), Config: cfg, Deps: deps, Log: slog.Default()}
			_, err := scan.ScanRepository(context.Background(), in, n)
			if (err != nil) != (tc.descErr != nil) {
				t.Fatalf("ScanRepository(%s) error = %v, want error %v", n, err, tc.descErr != nil)
			}
			if closes != 1 {
				t.Errorf("ScanRepository(%s) closed the view %d times, want 1", n, closes)
			}
		})
	}
}

// failingCloseView is a view whose Close fails.
type failingCloseView struct{ view }

func (failingCloseView) Close() error { return errors.New("stop git: no such process") }

func TestScanRepositoryReturnsASuccessfulScanWhenClosingTheViewFails(t *testing.T) {
	root := t.TempDir()
	n := repoName(t, "acme/alpha")
	if err := os.MkdirAll(filepath.Join(root, n.Folder()), 0o755); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	deps := scan.Deps{
		OpenRepository: func(string, domain.RepositoryName, []string) (ports.RepositoryView, error) {
			return failingCloseView{view{n}}, nil
		},
		ReadDescriptor: func(ports.RepositoryView) (ports.Descriptor, error) { return ports.Descriptor{}, nil },
	}
	cfg := core.Workspace{Repositories: []domain.RepositoryName{n}}
	in := scan.RepositoryInput{Root: root, WorkspaceDir: t.TempDir(), Config: cfg, Deps: deps, Log: slog.New(slog.NewTextHandler(&logs, nil))}
	got, err := scan.ScanRepository(context.Background(), in, n)
	if err != nil || got.Repository == nil || got.Repository.Name != n {
		t.Fatalf("ScanRepository(%s) = %+v, %v, want its Repository and no error", n, got.Repository, err)
	}
	if !strings.Contains(logs.String(), "no such process") {
		t.Errorf("ScanRepository(%s) logged %q, want a warning naming the close failure", n, logs.String())
	}
}

func TestScanRepositoryKeepsAFailedScanRetryableWhenClosingTheViewFails(t *testing.T) {
	root := t.TempDir()
	n := repoName(t, "acme/alpha")
	if err := os.MkdirAll(filepath.Join(root, n.Folder()), 0o755); err != nil {
		t.Fatal(err)
	}
	deps := scan.Deps{
		OpenRepository: func(string, domain.RepositoryName, []string) (ports.RepositoryView, error) {
			return failingCloseView{view{n}}, nil
		},
		ReadDescriptor: func(ports.RepositoryView) (ports.Descriptor, error) {
			return ports.Descriptor{}, retry.Retryable(errors.New("index.lock exists"))
		},
	}
	cfg := core.Workspace{Repositories: []domain.RepositoryName{n}}
	in := scan.RepositoryInput{Root: root, WorkspaceDir: t.TempDir(), Config: cfg, Deps: deps, Log: slog.Default()}
	_, err := scan.ScanRepository(context.Background(), in, n)
	if err == nil || !retry.IsRetryable(err) || !strings.Contains(err.Error(), "no such process") {
		t.Errorf("ScanRepository(%s) error = %v, want the retryable scan error joined with the close error", n, err)
	}
}
