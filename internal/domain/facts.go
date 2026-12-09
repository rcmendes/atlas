package domain

type Provenance string

const (
	Extracted Provenance = "Extracted"
	Inferred  Provenance = "Inferred"
)

type UnitKind string

const (
	Service UnitKind = "Service"
	Library UnitKind = "Library"
	Tool    UnitKind = "Tool"
	App     UnitKind = "App"
)

// Source stamps a fact with the Repository and commit it came from.
type Source struct {
	Repository RepositoryName `json:"repository"`
	SHA        string         `json:"sha"`
	Extractor  string         `json:"extractor"`
	Location   string         `json:"location"`
}

// UnitFact reports that a Unit exists. Later tickets add Component, Interface, Pin facts.
type UnitFact struct {
	UnitKey     UnitKey    `json:"unitKey"`
	Path        string     `json:"path"`
	DisplayName string     `json:"displayName"`
	Kind        UnitKind   `json:"kind"`
	Provenance  Provenance `json:"provenance"`
	Source      Source     `json:"source"`
}
