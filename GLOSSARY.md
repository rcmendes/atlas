# Atlas

Atlas maps a set of git repositories into a Map that AI agents read to understand which Software units exist, what they do, how they relate, and which Repositories and Components a new feature, integration, refactoring or extension will touch.

## Language

### Structure

**Workspace**:
The named set of Repositories that one Map covers. Atlas never scans or traverses anything outside it, including third-party libraries its Units use. The name, not a folder, is how a person or command refers to it.
_Avoid_: Organization, fleet, scope

**Workspace profile**:
A named part of a Workspace's configuration that lists its core Repositories, the git owners that count as its own, and the owners and Repositories Atlas must never expand into. A Workspace can hold several. Always written in full, never as "Profile".
_Avoid_: Profile, org config, ownership config

**Repository**:
A git repository scanned by Atlas. It is where code lives, not what the code is. Its role follows from what it holds: Units, Deployments, knowledge, or a mix.
_Avoid_: Repo (in prose), project, codebase, repository type

**Git owner**:
A git host plus a namespace path, such as `github.com/acme` or `gitlab.com/acme/platform`. It covers every Repository under that path, subgroups included. The same name on two hosts is two owners.
_Avoid_: Org, account, organisation (as an identifier)

**Core Repository**:
A Repository that a Workspace profile lists by name as part of the Workspace. Only core Repositories are cloned and mapped; a Repository can be core to several profiles.
_Avoid_: Main repo, owned repo, our repo

**Knowledge repository**:
A Repository that holds no Units but whose glossary, product areas, specifications and decision records Atlas reads to ground Unit profiles and Domains.
_Avoid_: Docs repo, wiki, hub (as a generic term)

**Software unit**:
A deployable or consumable piece of software at the level of a service or application: the thing a Repository's code *is*. A Repository holds one or more Units, and one Unit can span several Repositories (for example, its code in one and its Deployment in another). Short form: **Unit**.
_Avoid_: Module, project, system, app (as a generic term)

**Component**:
A named part inside a Unit that owns a slice of its behaviour, such as one bounded context in a modular monolith. Optional: a Unit with no Components is treated as one whole.
_Avoid_: Module (in prose), submodule, package, layer

**Unit key**:
What identifies a Unit across the Workspace: its Repository's remote name plus the path inside that Repository, such as `acme/platform/libs/billing-client`. When a Unit moves, its old key is kept as an alias.
_Avoid_: ID, slug, name (as an identifier)

**Component key**:
What identifies a Component: its Unit's key plus the Component's path inside the Unit, such as `acme/orders/crates/billing`. When a Component moves, its old key is kept as an alias.
_Avoid_: Component ID, module name

**Display name**:
The human-friendly name of a Unit, such as its package name. It need not be unique.
_Avoid_: Title, label

**Unit kind**:
The category of a Unit: Service, Library, Tool or App. In prose, write the kind with "unit" (a Service unit) so it is never read as a business term.
_Avoid_: Type, flavor

**Service unit**:
A Unit that runs as a long-lived process and that other Units reach over the network or through messaging.

**Library unit**:
A Unit that other Units consume as a build-time dependency.
_Avoid_: Package, SDK, shared code

**Client library**:
A Library unit that wraps a Service unit's API. Its users count as direct users of that API.
_Avoid_: SDK, client package, wrapper

**Tool unit**:
A Unit that people or pipelines run on demand, such as a CLI, script or job.

**App unit**:
A Unit that people use directly, such as a web, mobile or desktop front end.

**Domain**:
A business area, such as Payments or Scheduling, that groups Components, or whole Units that have no Components. A Unit can span several Domains through its Components.
_Avoid_: Area, vertical

**Entry point**:
A place where control or data enters a Unit or Component from outside: a route, handler, consumer, exported API or command.

**Deployment**:
The infrastructure definitions that provision or release a Unit. They can live in a different Repository from the Unit's code.
_Avoid_: Infra, ops config

### Interfaces and relationships

**Interface**:
A named thing a Unit exposes for others to use: an HTTP, gRPC or GraphQL API, a Topic, a published library package or a data store schema. A Unit *provides* or *uses* an Interface.
_Avoid_: endpoint (for the whole thing), API (as a generic term)

**Contract file**:
A file that declares an API Interface and its operations: an OpenAPI document, a `.proto` file or a GraphQL schema. Its operations become Entry points under that Interface. Not a synonym for Interface.

**gRPC Interface** / **GraphQL Interface**:
An Interface of kind gRPC (one `.proto` file; its `rpc` methods are the Entry points) or GraphQL (one schema file; its root Query, Mutation and Subscription fields are the Entry points).

**Topic**:
A named message channel that Units publish to or consume from.
_Avoid_: Channel, queue (as a generic term), stream

**Message type**:
What a message is, as the ecosystem names it: a Java or Kotlin event class, an Avro or proto schema record, an AsyncAPI message. When both sides name one, it is the Interface that Units publish and consume, and the Topic it travels on is routing recorded beside it. An ecosystem that names no message type falls back to the Topic as the Interface.
_Avoid_: Event class, payload, schema (as a generic term)

**Pin**:
The exact version of a Library unit's package or of an Interface's published contract that a using Unit has fixed.
_Avoid_: Lock, constraint

**Internal**:
Provided by a Unit inside the Workspace, recognised by a name prefix or a git owner that one of the Workspace profiles counts as its own.

**External library**:
A third-party library a Unit uses. The Map records its name, Pin and the module that declares it (one entry per declaring module); it is never scanned or traversed.
_Avoid_: Dependency (as a generic term), vendor lib

**External system**:
A third-party service outside the Workspace that Units call, publish to or read from, such as a payment provider. It appears in the Map by name only, with no Unit profile.
_Avoid_: Integration, third party, vendor

**Unresolved use**:
A use of an Interface whose provider Atlas could not identify, including a dependency that looks Internal but has no provider in the Workspace.
_Avoid_: Dangling edge, unknown dependency

**Relationship**:
A typed link between two Units, derived from one providing an Interface that the other uses, or from one packaging the other. Relationships connect Units, never Repositories.
_Avoid_: Edge, dependency (as a generic term)

**Permalink**:
The URL the Map stores on an Entry point or Requirement, pointing at its file and line at a commit SHA, or at the tracker. Written at scan time; never guessed for an unknown host. Not a Relationship.

**Depends on**:
A Relationship in which a Unit uses a Library unit's published package.

**Calls**:
A Relationship in which a Unit makes synchronous requests to a Service unit's API.

**Publishes / Consumes**:
A pair of Relationships in which Units send messages to, or receive messages from, the same Message type. Units join on the Message type when both sides name it, else on the Topic. Every Publishes / Consumes has a direction.

**Shares data store**:
A Relationship in which Units use the same data store schema.

**Bundles**:
A Relationship in which a Unit packages another Unit's build output inside its own.
_Avoid_: Embeds, wraps

### Knowledge

**Map**:
The knowledge base Atlas produces for a Workspace: every Unit with its Components, Unit profile, Interfaces, Relationships, Entry points, Domains and Requirement history.
_Avoid_: Catalog, knowledge graph, knowledge base (in prose)

**Map home**:
The git repository plus folder that holds one Workspace's Map. It is either a dedicated Map repository — whose git root is the Map folder itself — or an in-Repository Map.
_Avoid_: Map location, atlas folder (as a generic term)

**Map folder**:
The folder inside a Map home that holds the Workspace's `workspace.yaml` and its Map: the repository root of a dedicated Map repository, or `.atlas/` of an In-Repository Map.
_Avoid_: Workspace folder

**Workspace list**:
The list, kept on each machine, of the Workspaces whose Maps that machine can read: each one's name, Map home and Repositories, and, where the machine scans it, the folder holding its clones. Agents find the Workspace they are working in through it.
_Avoid_: Registry, workspaces file

**In-Repository Map**:
A Map home inside one of the Workspace's own Repositories, usually `.atlas/` at that Repository's root. The host Repository must be a core Repository of one of the Workspace profiles because Unit keys are derived from remote names.

**Map index**:
The compact listing of every Unit in the Map, one line each, that an agent reads first to pick candidates.
_Avoid_: Summary, table of contents

**Map view**:
The read-only page `atlas view` serves from a Map home: a Relationship graph of Units, an index of them, and a detail pane for one Unit. It draws what the Map says and never changes it.
_Avoid_: Dashboard, UI

**Unit profile**:
The description of what a Unit does: its purpose, Capabilities, Concepts, owning team and stack. Always written in full, never as "Profile".
_Avoid_: Profile, summary, README, description

**Stale unit profile**:
A Unit profile written before a change to its Unit that altered the Unit's Extracted facts, such as a new Component, Interface, Entry point or dependency. It is kept until it is rewritten.
_Avoid_: Stale profile, outdated profile, expired profile

**Root docs**:
A Repository's own README and AGENTS.md files at its root. Atlas records their paths and a hash of each, and never reads their content.
_Avoid_: Docs, readme files

**Docs drift**:
A change to a Repository's *Root docs* since a Unit profile was written. It is reported as a hint beside the Unit profile and never makes it stale.
_Avoid_: Stale docs, doc staleness

**Skipped path group**:
A folder or `exclude` entry that hid files from every Extractor in a Repository, recorded in the Map with the rule that matched it. Individual skipped files are not recorded.
_Avoid_: Ignored files, excluded files

**Capability**:
A business ability a Unit or Component provides, such as "issue refunds" or "compute shipping cost".
_Avoid_: Feature, function, responsibility

**Concept**:
A business entity a Unit or Component owns or uses, such as Order, Invoice or Shipment, named in the Workspace's own vocabulary.
_Avoid_: Entity, model, domain object

**Requirement**:
A uniquely identified piece of planned work, such as a product requirement or ticket, that changes cite.
_Avoid_: Ticket, story, issue (as generic terms)

**Requirement history**:
The Requirements whose changes touched a Unit or Component, read from the Workspace's pull requests and its git history.
_Avoid_: Changelog, audit trail

**Descriptor**:
A file in a Repository where people state or correct facts about its Units. What a Descriptor says wins over anything Atlas extracts or infers.
_Avoid_: Manifest, metadata file

**Extracted fact**:
A Map entry derived deterministically from source, manifests or configuration.

**Inferred fact**:
A Map entry produced by heuristics or an LLM, and marked so agents can weigh it accordingly.
_Avoid_: Guess, AI fact

**Enrichment**:
The pass that adds Inferred facts, such as Unit profiles, on top of the Extracted facts.

**Extractor**:
Atlas's support for one build system, framework or deployment tool: what turns that ecosystem's files into facts.
_Avoid_: Parser, scanner, plugin, language support

**Extractor settings**:
The parameters of one generic Extractor that a Workspace's configuration supplies, such as which classes publish messages or which annotations mark a listener. Settings never ship with a default that names a real organisation.
_Avoid_: Extractor config, plugin options

**Convention rule**:
A declarative rule in a Workspace's configuration that turns a house file convention into facts, without writing an Extractor.
_Avoid_: Custom rule, mapping

### Jobs

**Discovery**:
Finding which Units, Components and Repositories a piece of work involves, starting from a description of that work.

**Impact analysis**:
Finding what uses a given Unit, Component or Interface, and therefore what a change to it can affect.

**Scope definition**:
Turning a feature description into the set of Units, Components, Interfaces and Entry points the work will touch.

**Scope brief**:
The result of Scope definition: the Units and Components touched, the Interfaces changed or added, the Entry points to start from, the Repositories involved, and the Unknowns.
_Avoid_: Scope doc, plan, estimate

**Playbook**:
The guidance Atlas gives an agent for carrying out one Job against the Map.

**Harness**:
A coding agent Atlas installs its skill into, such as Claude Code, Codex or Devin.
_Avoid_: Agent (for the tool), IDE, client
