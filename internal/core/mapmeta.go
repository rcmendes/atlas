package core

import "github.com/rcmendes/atlas/internal/domain"

// Repository is a scanned Repository as recorded in the Map.
type Repository struct {
	Name          domain.RepositoryName `json:"name"`
	DefaultBranch string                `json:"defaultBranch"`
	SHA           string                `json:"sha"`
	// WebBase is the https URL of the Repository on its host, with no credentials; empty when the host gives no links.
	WebBase   string `json:"webBase,omitempty"`
	Knowledge bool   `json:"knowledge,omitempty"`
	// Docs are the Repository's own AGENTS.md and README files at its root, linked from its page.
	Docs []string `json:"docs,omitempty"`
	// Glossary holds the terms of a Knowledge repository, so Enrichment can use the Workspace's vocabulary.
	Glossary []domain.GlossaryTerm `json:"glossary,omitempty"`
}

// History says where Requirement history came from and whether it is partial; nil when no ID pattern is configured.
type History struct {
	Source  domain.RequirementSource `json:"source"`
	Partial bool                     `json:"partial"`
}
