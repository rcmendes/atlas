# Atlas

Atlas maps a set of git repositories into a Catalog that AI agents read to understand which Software units exist, what they do, how they relate, and which Repositories a new feature, integration, refactoring or extension will touch.

## Language

### Structure

**Workspace**:
The set of Repositories that one Catalog covers. Atlas never scans or traverses anything outside it, including third-party libraries its Units use.
_Avoid_: Organization, fleet, scope

**Repository**:
A git repository scanned by Atlas. It is where code lives, not what the code is.
_Avoid_: Repo (in prose), project, codebase

**Software unit**:
A deployable or consumable piece of software at the level of a service or application: the thing a Repository's code *is*. A Repository holds one or more Units, and one Unit can span several Repositories (for example, its code in one and its Deployment in another). Short form: **Unit**.
_Avoid_: Component (reserved for a part *inside* a Unit, as in C4), module, project, system, app (as a generic term)

**Unit key**:
What identifies a Unit across the Workspace: its Repository's remote name plus the path inside that Repository, such as `acme/platform/libs/billing-client`. When a Unit moves, its old key is kept as an alias.
_Avoid_: ID, slug, name (as an identifier)

**Display name**:
The human-friendly name of a Unit, such as its package name. It need not be unique.
_Avoid_: Title, label

**Unit kind**:
The category of a Unit: Service, Library, Tool or App.
_Avoid_: Type, flavor

**Service**:
A Unit that runs as a long-lived process and that other Units reach over the network or through messaging.

**Library**:
A Unit that other Units consume as a build-time dependency. A client library published alongside a Service is a Library Unit of its own.
_Avoid_: Package, SDK, shared code

**Tool**:
A Unit that people or pipelines run on demand, such as a CLI, script or job.

**App**:
A Unit that people use directly, such as a web, mobile or desktop front end.

**Domain**:
A business area that groups Units, such as Payments or Catalog. A Unit belongs to at most one Domain.
_Avoid_: Bounded context (in prose), area, vertical

**Entry point**:
A place where control or data enters a Unit from outside: a route, handler, consumer, exported API or command.

**Deployment**:
The infrastructure definitions that provision or release a Unit. They can live in a different Repository from the Unit's code.
_Avoid_: Infra, ops config

### Interfaces and relationships

**Interface**:
A named thing a Unit exposes for others to use: an HTTP or gRPC API, a message channel, a published library package or a data store schema. A Unit *provides* or *uses* an Interface.
_Avoid_: Contract, endpoint (for the whole thing), API (as a generic term)

**External library**:
A third-party library a Unit uses. The Catalog records only its name and the version the Unit pins; it is never scanned or traversed.
_Avoid_: Dependency (as a generic term), vendor lib

**External system**:
A third-party service outside the Workspace that Units call, publish to or read from, such as a payment provider. It appears in the Catalog by name only, with no Profile.
_Avoid_: Integration, third party, vendor

**Unresolved use**:
A use of an Interface whose provider Atlas could not identify, including a dependency that looks internal but has no provider in the Workspace.
_Avoid_: Dangling edge, unknown dependency

**Relationship**:
A typed link between two Units, derived from one providing an Interface that the other uses. Relationships connect Units, never Repositories.
_Avoid_: Edge, link, dependency (as a generic term)

**Depends on**:
A Relationship in which a Unit uses a Library's published package.

**Calls**:
A Relationship in which a Unit makes synchronous requests to a Service's API.

**Publishes / Consumes**:
A pair of Relationships in which Units send messages to, or receive messages from, the same message channel.

**Shares data store**:
A Relationship in which Units use the same data store schema.

### Knowledge

**Catalog**:
The knowledge base Atlas produces: every Unit with its Profile, Interfaces, Relationships, Entry points and Domain across the scanned Repositories.
_Avoid_: Knowledge graph, knowledge base (in prose)

**Catalog index**:
The compact listing of every Unit in the Catalog, one line each, that an agent reads first to pick candidates.
_Avoid_: Summary, table of contents

**Profile**:
The description of what a Unit does: its purpose, Capabilities, Concepts, owning team and stack.
_Avoid_: Summary, README, description

**Stale profile**:
A Profile written before the latest change to its Unit's Repository, kept until it is rewritten.
_Avoid_: Outdated profile, expired profile

**Capability**:
A business ability a Unit provides, such as "issue refunds" or "compute shipping cost".
_Avoid_: Feature, function, responsibility

**Concept**:
A business entity a Unit owns or uses, such as Order, Invoice or Shipment.
_Avoid_: Entity, model, domain object

**Descriptor**:
A file in a Repository where people state or correct facts about its Units. What a Descriptor says wins over anything Atlas extracts or infers.
_Avoid_: Manifest, metadata file

**Extracted fact**:
A Catalog entry derived deterministically from source, manifests or configuration.

**Inferred fact**:
A Catalog entry produced by heuristics or an LLM, and marked so agents can weigh it accordingly.
_Avoid_: Guess, AI fact

**Enrichment**:
The pass that adds Inferred facts, such as Profiles, on top of the Extracted facts.

### Jobs

**Discovery**:
Finding which Units and Repositories a piece of work involves, starting from a description of that work.

**Impact analysis**:
Finding what uses a given Unit or Interface, and therefore what a change to it can affect.

**Scope definition**:
Turning a feature description into the set of Units, Interfaces and Entry points the work will touch.

**Scope brief**:
The result of Scope definition: the Units touched, the Interfaces changed or added, the Entry points to start from, the Repositories involved, and the Unknowns.
_Avoid_: Scope doc, plan, estimate

**Playbook**:
The guidance Atlas gives an agent for carrying out one Job against the Catalog.
