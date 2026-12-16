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
	// Line is the 1-based line of the fact inside Location, when the Extractor knows it.
	Line int `json:"line,omitempty"`
}

// Component is a named part inside a Unit, keyed by the Unit key plus its path inside the Unit.
type Component struct {
	Key         ComponentKey `json:"key"`
	Path        string       `json:"path"`
	DisplayName string       `json:"displayName"`
	Provenance  Provenance   `json:"provenance"`
	Source      Source       `json:"source"`
	Domains     []string     `json:"domains,omitempty"`
	// Aliases are the keys this Component had before it moved.
	Aliases []ComponentKey `json:"aliases,omitempty"`
	// Removed is set by a Descriptor fact that deletes the Component.
	Removed bool `json:"removed,omitempty"`

	Requirements []RequirementEntry `json:"requirements,omitempty"`
}

// RequirementSource says where a Requirement history entry came from.
type RequirementSource string

const (
	CommitSource      RequirementSource = "commit"
	PullRequestSource RequirementSource = "pull_request"
	MixedSource       RequirementSource = "mixed" // both pull requests and commits cite it: per entry, or across the history
)

// RequirementEntry records a Requirement cited by changes that touched a Unit or Component.
type RequirementEntry struct {
	ID      RequirementID     `json:"id"`
	Source  RequirementSource `json:"source"`
	Commits []string          `json:"commits"`
	// PullRequests are the numbers of the citing pull requests (Commits then holds their merge commits alongside any direct commits).
	PullRequests []int `json:"pullRequests,omitempty"`
	// URL opens the tracker item; Hint is the title of the first pull request that cites the Requirement.
	URL  string `json:"url,omitempty"`
	Hint string `json:"hint,omitempty"`
}

// Commit is one default-branch commit: its full message and the repository paths it changed.
type Commit struct {
	SHA     string
	Message string
	Files   []string
	// PR is the pull request number when this change is a merged pull request's description (0 for a plain commit).
	PR int
	// PRTitle is that pull request's title (empty for a plain commit).
	PRTitle string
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
	// PinScope and PinExpr are set when the declaring manifest did not state the Pin itself: PinScope is the
	// PinScope ID whose inheritance chain the core consults, PinExpr the version text it found (possibly a
	// ${property}) or empty when the manifest states none. The core resolves them against every Repository.
	PinScope string `json:"pinScope,omitempty"`
	PinExpr  string `json:"pinExpr,omitempty"`
	Source   Source `json:"source"`
}

// PinScope is what one build file offers to the build files below it: the Pins it manages by name, the
// properties it defines, the bills of materials it imports and the PinScope it inherits from. IDs are shared across
// Repositories, so a Pin inherited from a parent in another Repository can be resolved in the core merge.
type PinScope struct {
	ID      string            `json:"id"`
	Parent  string            `json:"parent,omitempty"`
	Imports []string          `json:"imports,omitempty"`
	Managed map[string]string `json:"managed,omitempty"`
	Props   map[string]string `json:"props,omitempty"`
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

	Components   []Component    `json:"components,omitempty"`
	Dependencies []Dependency   `json:"dependencies,omitempty"`
	PinScopes    []PinScope     `json:"pinScopes,omitempty"`
	Provides     []Interface    `json:"provides,omitempty"`
	Uses         []InterfaceUse `json:"uses,omitempty"`
	Deployments  []Deployment   `json:"deployments,omitempty"`
	Bundles      []Bundle       `json:"bundles,omitempty"`
	EntryPoints  []EntryPoint   `json:"entryPoints,omitempty"`
	// Profile is a Unit profile stated in a Descriptor; it is never overwritten.
	Profile *UnitProfile `json:"profile,omitempty"`
}

// Deployment is shallow (ADR-0004): the tool, the Unit it deploys, and the names of the Topics (message brokers)
// and data stores it links the Unit to, where the deployment config makes that evident.
type Deployment struct {
	Tool       string   `json:"tool"`
	Unit       UnitKey  `json:"unit"`
	Topics     []string `json:"topics,omitempty"`
	DataStores []string `json:"dataStores,omitempty"`
	// BrokerLevel says Topics holds broker-level hints (a compose broker service, a broker env var name): they name
	// no Topic and no direction, so they stay a Deployment fact and never become Publishes / Consumes.
	BrokerLevel bool   `json:"brokerLevel,omitempty"`
	Source      Source `json:"source"`
}

// Bundle says the Unit packages the build output of another Unit.
type Bundle struct {
	To     UnitKey `json:"to"`
	Source Source  `json:"source"`
}

type InterfaceKind string

const (
	HTTP    InterfaceKind = "HTTP"
	GRPC    InterfaceKind = "gRPC"
	GraphQL InterfaceKind = "GraphQL"
	// Package is a published package name (crate, module, npm or pub package) a Unit provides.
	Package InterfaceKind = "package"
	// Message is a Message type (ADR-0017): the class a listener receives, with the Topics it travels on beside it.
	Message InterfaceKind = "message"
)

// Interface is something a Unit provides for others to use. BaseHosts are the host names of the servers its contract declares.
type Interface struct {
	Kind       InterfaceKind `json:"kind"`
	Name       string        `json:"name"`
	BaseHosts  []Host        `json:"baseHosts,omitempty"`
	Provenance Provenance    `json:"provenance"`
	Source     Source        `json:"source"`
	// Component is set on a package Interface that belongs to one Component of the Unit (a published Maven module
	// inside a service's build); empty when the Unit as a whole provides it.
	Component ComponentKey `json:"component,omitempty"`
	// Topics are the Topics a Message type travels on, sorted; set on Message Interfaces only.
	Topics []string `json:"topics,omitempty"`
	// Direction is Publishes on a Message type the Unit publishes; empty on one it consumes, so maps written before
	// publishing was read keep their shape.
	Direction Direction `json:"direction,omitempty"`
}

type UseKind string

const (
	EnvVarUse UseKind = "env-var"
	HostUse   UseKind = "host"
	// InfraVarUse is an env var that points at infrastructure or a data store, not at another Unit's API.
	InfraVarUse UseKind = "infra-var"
	// ContractUse is a pinned contract: a provider Repository, release tag (the Pin) and contract asset.
	ContractUse UseKind = "pinned-contract"
	// MessageUse is a Unit consuming or publishing (Direction) a Message type; Name is the type's qualified name.
	MessageUse UseKind = "message-type"
	// TopicUse is a Unit consuming or publishing (Direction) untyped messages on a Topic its source names by a
	// string literal; Name is the Topic. It joins Units only when no Message type is named.
	TopicUse UseKind = "topic"
	// UnresolvedPayloadUse is a listener or publish-site payload type that its own file's package and imports do not resolve; Name
	// is the type as written. It is an Unresolved use, never a Relationship.
	UnresolvedPayloadUse UseKind = "unresolved-payload"
	// GraphQLSchemaUse is a Unit generating a client from a GraphQL schema a codegen config names; Name is the
	// schema path as the config states it, without leading relative parts. Endpoints and credentials are never recorded.
	GraphQLSchemaUse UseKind = "graphql-schema"
)

type EntryPointKind string

const (
	// RouteEntry is an HTTP route a Unit or Component serves.
	RouteEntry EntryPointKind = "route"
	// HandlerEntry is a handler, consumer or listener that receives work from outside.
	HandlerEntry EntryPointKind = "handler"
	// ConsumerEntry is a queue or topic consumer.
	ConsumerEntry EntryPointKind = "consumer"
	// ExportedAPIEntry is an exported API a Library or Tool offers.
	ExportedAPIEntry EntryPointKind = "exported-api"
	// CommandEntry is a CLI command or subcommand.
	CommandEntry EntryPointKind = "command"
	// OperationEntry is one operation of an API contract; the Interface kind says the protocol.
	OperationEntry EntryPointKind = "operation"
)

// EntryPoint is a place where control or data enters a Unit or Component from outside
// (GLOSSARY.md). Component is empty when the Unit itself holds it.
type EntryPoint struct {
	Component ComponentKey   `json:"component,omitempty"`
	Kind      EntryPointKind `json:"kind"`
	Name      string         `json:"name"`
	Source    Source         `json:"source"`
	// Interface is the Interface a contract operation belongs to; empty for entry points that belong to none.
	Interface *InterfaceRef `json:"interface,omitempty"`
	// URL opens the entry point's file at the scanned SHA; empty when the Repository host gives no links.
	URL string `json:"url,omitempty"`
}

// InterfaceRef names an Interface by kind and name.
type InterfaceRef struct {
	Kind InterfaceKind `json:"kind"`
	Name string        `json:"name"`
}

// InterfaceUse is a Unit referring to an HTTP Interface by env var name or base-URL host; InfraVarUse records
// an env var that points at infrastructure or a data store instead.
// Only the name is recorded, never a config value.
type InterfaceUse struct {
	Kind   UseKind `json:"kind"`
	Name   string  `json:"name"`
	Source Source  `json:"source"`
	// Provider and Pin are set on ContractUse only; Name is then the contract asset.
	Provider RepositoryName `json:"provider,omitempty"`
	Pin      string         `json:"pin,omitempty"`
	// Topics are the Topics a MessageUse travels on, as the listener source names them.
	Topics []string `json:"topics,omitempty"`
	// Direction is Consumes (or empty) on a listener's use and Publishes on a publish site's.
	Direction Direction `json:"direction,omitempty"`
}

// Direction says which way a Unit's messages travel on a Topic.
type Direction string

const (
	// Publishes means the Unit sends messages to the Topic.
	Publishes Direction = "publishes"
	// Consumes means the Unit receives messages from the Topic.
	Consumes Direction = "consumes"
)

// TopicGrant says a Unit, named only by the name a Convention rule's placeholder matched, reads or writes a Topic.
// The file that states it may sit in a Repository other than the Unit's, so the Extractor cannot name the Unit:
// the core merge matches the name to the Units of the Workspace. A grant is Inferred, and holds the Topic name only.
type TopicGrant struct {
	Unit      string    `json:"unit"`
	Topic     string    `json:"topic"`
	Direction Direction `json:"direction"`
	Source    Source    `json:"source"`
}

// JoinKey says what a Publishes / Consumes Relationship joined its Units on (ADR-0017): the Message type when the
// ecosystem names one, else the Topic.
type JoinKey string

// JoinMessageType joins Units on a Message type both sides name, whatever Topic each side names or leaves to config.
const JoinMessageType JoinKey = "message-type"

// JoinTopic joins Units on the Topic, because no Message type is named.
const JoinTopic JoinKey = "topic"

// ConfigStatus says how configuration (a Topic ACL file) stands toward a Publishes / Consumes Relationship that source
// code evidences (ADR-0017). Configuration only annotates: it never overrides or removes the source evidence.
type ConfigStatus string

// ConfigConfirmed means configuration lists the Topic with the same direction, for the same Unit.
const ConfigConfirmed ConfigStatus = "confirmed"

// ConfigMismatch means configuration names the Unit but does not list the Topic with that direction.
const ConfigMismatch ConfigStatus = "mismatch"
