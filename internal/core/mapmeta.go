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
	// Profiles names the Workspace profiles whose Core Repositories include this one, in workspace.yaml order;
	// recomputed on every scan.
	Profiles []string `json:"profiles,omitempty"`
	// Docs are the Repository's own AGENTS.md and README files at its root, linked from its page.
	Docs []string `json:"docs,omitempty"`
	// DocHashes are the git blob hashes of Docs at the scanned commit, never their content; they reveal Docs drift.
	DocHashes map[string]string `json:"docHashes,omitempty"`
	// Skipped lists the folders and exclude entries that hid files from every Extractor, with the rule that matched; never files.
	Skipped []SkippedGroup `json:"skipped,omitempty"`
	// Partial says an Extractor stopped before reading the whole Repository (a time budget ran out, or no reader was
	// available), so its facts may be missing; the scan summary shows the warning.
	Partial bool `json:"partial,omitempty"`
	// Glossary holds the terms of a Knowledge repository, so Enrichment can use the Workspace's vocabulary.
	Glossary []domain.GlossaryTerm `json:"glossary,omitempty"`
}

// SkippedGroup is a folder or exclude entry that hid files from the Repository's Extractors, and the rule that did it.
type SkippedGroup struct {
	Path string `json:"path"`
	Rule string `json:"rule"`
}

// History says where Requirement history came from and whether it is partial; nil when no ID pattern is configured.
type History struct {
	Source  domain.RequirementSource `json:"source"`
	Partial bool                     `json:"partial"`
}
