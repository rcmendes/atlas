package cli

import (
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/rcmendes/atlas/internal/adapters/anthropic"
	"github.com/rcmendes/atlas/internal/adapters/cargo"
	"github.com/rcmendes/atlas/internal/adapters/codeowners"
	"github.com/rcmendes/atlas/internal/adapters/conventions"
	"github.com/rcmendes/atlas/internal/adapters/descriptor"
	"github.com/rcmendes/atlas/internal/adapters/docker"
	"github.com/rcmendes/atlas/internal/adapters/entrypoints"
	"github.com/rcmendes/atlas/internal/adapters/ghpr"
	"github.com/rcmendes/atlas/internal/adapters/gitrepo"
	"github.com/rcmendes/atlas/internal/adapters/glossary"
	"github.com/rcmendes/atlas/internal/adapters/gomod"
	"github.com/rcmendes/atlas/internal/adapters/graphql"
	"github.com/rcmendes/atlas/internal/adapters/grpc"
	"github.com/rcmendes/atlas/internal/adapters/httpuse"
	"github.com/rcmendes/atlas/internal/adapters/jvmmessaging"
	"github.com/rcmendes/atlas/internal/adapters/jvmmessaging/treesitter"
	"github.com/rcmendes/atlas/internal/adapters/maven"
	"github.com/rcmendes/atlas/internal/adapters/npm"
	"github.com/rcmendes/atlas/internal/adapters/openapi"
	"github.com/rcmendes/atlas/internal/adapters/productareas"
	"github.com/rcmendes/atlas/internal/adapters/pub"
	"github.com/rcmendes/atlas/internal/adapters/tauri"
	"github.com/rcmendes/atlas/internal/buildinfo"
	"github.com/rcmendes/atlas/internal/config"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/enrich"
	"github.com/rcmendes/atlas/internal/maprepo"
	"github.com/rcmendes/atlas/internal/mapwriter"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/retry"
	"github.com/rcmendes/atlas/internal/runjournal"
	"github.com/rcmendes/atlas/internal/scan"
)

// extractors is a variable so tests can add a second Extractor; scanDeps sorts them by stage.
var extractors = func() []ports.Extractor {
	return []ports.Extractor{cargo.Extractor{}, codeowners.Extractor{}, gomod.Extractor{}, maven.Extractor{}, pub.Extractor{}, pub.NativeAssetsExtractor{}, npm.Extractor{}, openapi.Extractor{}, grpc.Extractor{}, graphql.Extractor{}, httpuse.Extractor{}, docker.Extractor{}, jvmmessaging.Extractor{NewParser: jvmParser}, entrypoints.Extractor{}, tauri.Extractor{}}
}

// jvmParser builds the Java parser the JVM messaging Extractor reads source with: the pure-Go tree-sitter build
// (docs/spikes/jvm-parser-build.md). A variable so tests can supply a canned parser, or nil to stand for a binary
// with no parser build, where a configured Extractor says so in the scan summary and records its Repositories partial.
var jvmParser = func() jvmmessaging.Parser { return treesitter.New() }

// pullRequests is a variable so tests can replace GitHub access with a fake; it errors when access is unavailable.
var pullRequests = func(name domain.RepositoryName, base, since string) ([]ports.PullRequest, string, error) {
	return ghpr.Reader{}.MergedPullRequests(name, base, since)
}

// retryPolicy is a variable so tests can replace the waits between attempts; the zero value is the real policy.
var retryPolicy retry.Policy

// newProvider is a variable so tests can supply a fake provider; the API key comes from the
// environment, and workspace.yaml's enrichment block only overrides the defaults.
var newProvider = func(e config.Enrichment) (ports.ProfileProvider, error) {
	e = e.Effective()
	key := os.Getenv(e.APIKeyEnv)
	if key == "" {
		return nil, fmt.Errorf("environment variable %s is not set: export it for API-mode Enrichment, or run /atlas-enrich in your agent (Agent mode)", e.APIKeyEnv)
	}
	return anthropic.Of(e.Model, key, "")
}

// scanDeps wires the adapters the scan use case needs; the vars above keep the test seams.
func scanDeps() scan.Deps {
	return scan.Deps{
		LoadWorkspace: loadWorkspace,
		Clones:        listClones,
		OpenRepository: func(dir string, name domain.RepositoryName, exclude []string) (ports.RepositoryView, error) {
			return gitrepo.Open(dir, name, exclude)
		},
		ReadDescriptor:   descriptor.Read,
		ReadGlossary:     glossary.Read,
		ReadProductAreas: productareas.Read,
		PullRequests:     pullRequests,
		Extractors: func(rules []domain.ConventionRule) []ports.Extractor {
			xs := append(extractors(), conventions.Extractor{Rules: rules})
			sort.SliceStable(xs, func(i, j int) bool { return xs[i].Stage() < xs[j].Stage() })
			return xs
		},
		ReadPrevious:     mapwriter.ReadPrevious,
		WriteMap:         mapwriter.Write,
		WriteScanTime:    maprepo.WriteLocalScanTime,
		Retry:            retryPolicy,
		JournalPath:      func(dir string) (string, error) { return runjournal.Path(dir, "scan") },
		Version:          buildinfo.Version,
		EnrichmentActive: func(dir string) (string, error) { return enrich.Active(dir, time.Now) },
		WithJournalLock:  enrich.WithJournalLock,
		WithMapLock:      enrich.WithMapLock,
	}
}
