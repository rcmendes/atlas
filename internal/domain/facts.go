package domain

import "fmt"

type Provenance string

const (
	// Descriptor facts are stated by people and win over Extracted, which win over Inferred.
	Descriptor Provenance = "Descriptor"
	Extracted  Provenance = "Extracted"
	Inferred   Provenance = "Inferred"
)

type UnitKind string

const (
	Service UnitKind = "Service"
	Library UnitKind = "Library"
	Tool    UnitKind = "Tool"
	App     UnitKind = "App"
)

// UnitKindFrom validates a kind name.
func UnitKindFrom(s string) (UnitKind, error) {
	switch k := UnitKind(s); k {
	case Service, Library, Tool, App:
		return k, nil
	}
	return "", fmt.Errorf("invalid unit kind %q: expected Service, Library, Tool or App", s)
}

// Source stamps a fact with the Repository and commit it came from.
type Source struct {
	Repository RepositoryName `json:"repository"`
	SHA        string         `json:"sha"`
	Extractor  string         `json:"extractor"`
	Location   string         `json:"location"`
}

// Component is a named part inside a Unit, keyed by the Unit key plus its path inside the Unit.
type Component struct {
	Key         ComponentKey `json:"key"`
	Path        string       `json:"path"`
	DisplayName string       `json:"displayName"`
	Provenance  Provenance   `json:"provenance"`
	Source      Source       `json:"source"`
	Domains     []string     `json:"domains,omitempty"`
	// Removed is set by a Descriptor fact that deletes the Component.
	Removed bool `json:"removed,omitempty"`

	Requirements []RequirementEntry `json:"requirements,omitempty"`
}

// RequirementSource says where a Requirement history entry came from.
type RequirementSource string

const CommitSource RequirementSource = "commit"

// RequirementEntry records a Requirement cited by changes that touched a Unit or Component.
type RequirementEntry struct {
	ID      RequirementID     `json:"id"`
	Source  RequirementSource `json:"source"`
	Commits []string          `json:"commits"`
}

// Commit is one default-branch commit: its full message and the repository paths it changed.
type Commit struct {
	SHA     string
	Message string
	Files   []string
}

type DependencyKind string

const (
	PathDependency     DependencyKind = "path"
	GitDependency      DependencyKind = "git"
	RegistryDependency DependencyKind = "registry"
)

// Dependency is a raw use of a package, before the core decides whether it is Internal or an External library.
// Component is empty when the Unit itself declares it.
type Dependency struct {
	Component ComponentKey   `json:"component,omitempty"`
	Name      string         `json:"name"`
	Kind      DependencyKind `json:"kind"`
	GitURL    string         `json:"gitUrl,omitempty"`
	Pin       string         `json:"pin,omitempty"`
	Source    Source         `json:"source"`
}

// UnitFact reports that a Unit exists, with its Components and the dependencies its manifests declare.
type UnitFact struct {
	UnitKey     UnitKey    `json:"unitKey"`
	Path        string     `json:"path"`
	DisplayName string     `json:"displayName"`
	Kind        UnitKind   `json:"kind"`
	Provenance  Provenance `json:"provenance"`
	Source      Source     `json:"source"`
	Owner       string     `json:"owner,omitempty"`
	Domains     []string   `json:"domains,omitempty"`
	// Removed is set by a Descriptor fact that deletes the Unit.
	Removed bool `json:"removed,omitempty"`

	Components   []Component  `json:"components,omitempty"`
	Dependencies []Dependency `json:"dependencies,omitempty"`
}
