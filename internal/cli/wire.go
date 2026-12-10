package cli

import (
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/apoema/atlas/internal/adapters/anthropic"
	"github.com/apoema/atlas/internal/adapters/cargo"
	"github.com/apoema/atlas/internal/adapters/codeowners"
	"github.com/apoema/atlas/internal/adapters/conventions"
	"github.com/apoema/atlas/internal/adapters/descriptor"
	"github.com/apoema/atlas/internal/adapters/docker"
	"github.com/apoema/atlas/internal/adapters/entrypoints"
	"github.com/apoema/atlas/internal/adapters/ghpr"
	"github.com/apoema/atlas/internal/adapters/gitrepo"
	"github.com/apoema/atlas/internal/adapters/glossary"
	"github.com/apoema/atlas/internal/adapters/gomod"
	"github.com/apoema/atlas/internal/adapters/httpuse"
	"github.com/apoema/atlas/internal/adapters/npm"
	"github.com/apoema/atlas/internal/adapters/openapi"
	"github.com/apoema/atlas/internal/adapters/productareas"
	"github.com/apoema/atlas/internal/adapters/pub"
	"github.com/apoema/atlas/internal/adapters/tauri"
	"github.com/apoema/atlas/internal/config"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/maprepo"
	"github.com/apoema/atlas/internal/mapwriter"
	"github.com/apoema/atlas/internal/ports"
	"github.com/apoema/atlas/internal/scan"
)

// extractors is a variable so tests can add a second Extractor; scanDeps sorts them by stage.
var extractors = func() []ports.Extractor {
	return []ports.Extractor{cargo.Extractor{}, codeowners.Extractor{}, gomod.Extractor{}, pub.Extractor{}, pub.NativeAssetsExtractor{}, npm.Extractor{}, openapi.Extractor{}, httpuse.Extractor{}, docker.Extractor{}, entrypoints.Extractor{}, tauri.Extractor{}}
}

// pullRequests is a variable so tests can replace GitHub access with a fake; it errors when access is unavailable.
var pullRequests = func(name domain.RepositoryName, base string) ([]ports.PullRequest, error) {
	return ghpr.Reader{}.MergedPullRequests(name, base)
}

// newProvider is a variable so tests can supply a fake provider; the API key comes from the environment.
var newProvider = func(e config.Enrichment) (ports.ProfileProvider, error) {
	if e.Provider == "" {
		return nil, errors.New("no enrichment provider: set enrichment.provider and enrichment.model in workspace.yaml")
	}
	key := os.Getenv(e.APIKeyEnv)
	if key == "" {
		return nil, fmt.Errorf("environment variable %s is not set", e.APIKeyEnv)
	}
	return anthropic.Of(e.Model, key, "")
}

// scanDeps wires the adapters the scan use case needs; the vars above keep the test seams.
func scanDeps() scan.Deps {
	return scan.Deps{
		LoadWorkspace: config.Load,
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
		ReadPrevious:  mapwriter.ReadPrevious,
		WriteMap:      mapwriter.Write,
		WriteScanTime: maprepo.WriteLocalScanTime,
	}
}
