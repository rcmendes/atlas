package core

import (
	"regexp"

	"github.com/rcmendes/atlas/internal/domain"
)

type Workspace struct {
	Repositories []domain.RepositoryName
	// RemoteURLs holds the remote URLs of Repositories, in the same order; it is what clones need.
	RemoteURLs []string
	// Knowledge lists Repositories flagged as Knowledge repositories here, so no Descriptor is needed in them.
	Knowledge []domain.RepositoryName
	// Internal says what makes a dependency Internal: a name prefix or a git organisation.
	InternalPrefixes, InternalOrgs []string
	// RequirementPattern matches Requirement IDs in commit messages; nil when not configured.
	RequirementPattern *regexp.Regexp
	// Exclude lists Repository-relative paths (prefixes or path.Match globs) Atlas never maps, in every Repository.
	Exclude     []string
	Conventions []domain.ConventionRule
	// Enrichment configures API-mode Enrichment; zero when not configured. The API key is never stored here.
	Enrichment Enrichment
}

// Enrichment names the provider and model, and the environment variable that holds the API key.
type Enrichment struct {
	Provider, Model, APIKeyEnv string
}
