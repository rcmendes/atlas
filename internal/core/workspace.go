package core

import (
	"regexp"
	"slices"

	"github.com/rcmendes/atlas/internal/domain"
)

// Workspace is what workspace.yaml configures. Repositories, RemoteURLs and Knowledge are the union of every
// Workspace profile's Core Repositories, in order of first appearance, plus those of the old repositories key.
type Workspace struct {
	Profiles     []WorkspaceProfile
	Repositories []domain.RepositoryName
	// RemoteURLs holds the remote URLs of Repositories, in the same order; it is what clones need.
	RemoteURLs []string
	// Knowledge lists Repositories flagged as Knowledge repositories here, so no Descriptor is needed in them.
	Knowledge []domain.RepositoryName
	// Internal says what makes a dependency Internal: a name prefix or a git organisation.
	InternalPrefixes, InternalOrgs []string
	// RequirementPattern matches Requirement IDs in commit messages; nil when not configured.
	RequirementPattern *regexp.Regexp
	// RequirementURL is an http(s) template with one {id}; empty leaves Requirements as plain IDs.
	RequirementURL string
	// Exclude lists Repository-relative paths (prefixes or path.Match globs) Atlas never maps, in every Repository.
	Exclude     []string
	Conventions []domain.ConventionRule
	// ExtractorSettings holds the extractors section: each Extractor's settings by its name, then by key.
	// The scan checks the names and keys against the Extractors it runs; nil when the section is absent.
	ExtractorSettings map[string]map[string]any
	// Enrichment holds what workspace.yaml's enrichment block sets; zero when it has none. The
	// API key is never stored here.
	Enrichment Enrichment
}

// WorkspaceProfile is one named view over the Workspace: its Core Repositories, and the Git owners and name
// prefixes it counts as its own.
type WorkspaceProfile struct {
	Name string
	// Repositories are the profile's Core Repositories; RemoteURLs holds their URLs as written, in the same order.
	Repositories []domain.RepositoryName
	RemoteURLs   []string
	Owners       []domain.GitOwner
	Prefixes     []string
}

// WorkspaceProfile returns the Workspace profile with that name, and whether it exists.
func (w Workspace) WorkspaceProfile(name string) (WorkspaceProfile, bool) {
	for _, p := range w.Profiles {
		if p.Name == name {
			return p, true
		}
	}
	return WorkspaceProfile{}, false
}

// ProfilesOf names the Workspace profiles that list n as a Core Repository, in workspace.yaml order.
func (w Workspace) ProfilesOf(n domain.RepositoryName) []string {
	var names []string
	for _, p := range w.Profiles {
		if slices.Contains(p.Repositories, n) {
			names = append(names, p.Name)
		}
	}
	return names
}

// Classifier decides Internal from every Workspace profile's own Git owners and name prefixes, plus those of the
// old internal key.
func (w Workspace) Classifier() Classifier {
	c := Classifier{Prefixes: slices.Clone(w.InternalPrefixes), Orgs: w.InternalOrgs}
	for _, p := range w.Profiles {
		c.Prefixes = append(c.Prefixes, p.Prefixes...)
		c.Owners = append(c.Owners, p.Owners...)
	}
	return c
}

// Enrichment names the provider and model, and the environment variable that holds the API key.
type Enrichment struct {
	Provider, Model, APIKeyEnv string
}

// DefaultEnrichmentModel is the model API-mode Enrichment uses when workspace.yaml names none:
// the current Sonnet.
const DefaultEnrichmentModel = "claude-sonnet-5-5"

// Configured reports whether workspace.yaml has an enrichment block.
func (e Enrichment) Configured() bool { return e != Enrichment{} }

// Effective fills what workspace.yaml left out, so ANTHROPIC_API_KEY alone selects API mode:
// Anthropic, DefaultEnrichmentModel and the ANTHROPIC_API_KEY environment variable.
func (e Enrichment) Effective() Enrichment {
	if e.Provider == "" {
		e.Provider = "anthropic"
	}
	if e.Model == "" {
		e.Model = DefaultEnrichmentModel
	}
	if e.APIKeyEnv == "" {
		e.APIKeyEnv = "ANTHROPIC_API_KEY"
	}
	return e
}
