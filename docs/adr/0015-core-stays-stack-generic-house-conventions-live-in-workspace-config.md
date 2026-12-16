# The core stays stack-generic; one organisation's house conventions live in its Workspace configuration

Atlas is a public repository, and its work scenario (design §1) means it will be pointed at private organisations whose conventions are themselves internal knowledge. Some examples: the fully qualified name of a house event-publisher class, the folder layout of a shared deployment-config Repository, an in-house build plugin, internal Repository or Topic names. So no Extractor, Playbook, test fixture or document in this repository may name or encode one organisation's conventions. An Extractor supports an ecosystem in general (Maven, Kafka on Spring, Helm values). Anything specific to one organisation enters only as a Convention rule or other `workspace.yaml` configuration, which lives in that Workspace's private Map home.

The same rule covers ideas taken from earlier, organisation-specific tools. They are re-designed here from their lessons and aggregate evidence, never ported as code. Their fixtures and examples are rewritten with neutral names.

## Considered Options

- **Port an existing organisation-specific scanner's code into Atlas**: fastest path to JVM and Kafka support, but its identifiers, fixtures and history would publish internal knowledge. Rejected.
- **Keep a private fork for one organisation**: no leak, but a permanent sync cost and two diverging Extractor sets. Rejected.
- **Make Atlas private**: removes the concern, but gives up the public install path (ADR-0007). Rejected.

## Where the specifics go

They are split by their nature:
- A parameter of a generic Extractor is an **Extractor setting** for that Extractor. Examples: which classes publish messages, which annotations mark a listener.
- A house file layout that yields facts is a new **Convention rule** kind, beside the existing pinned-contract kind. Examples: per-service topic ACL files in a shared deployment-config Repository, or an in-house build plugin's element naming a GraphQL provider.

Neither kind ships with a default that names a real organisation.

## Consequences

An Extractor that needs an organisation's specifics takes them only through these two mechanisms. Reviews of Extractor pull requests check fixtures and test names for organisation-specific identifiers.
