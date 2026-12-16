# A message Interface is named by its Message type when the ecosystem names one, else by its Topic; only topic-level config evidences Publishes / Consumes on its own

When an ecosystem names what a message *is*, such as a Java or Kotlin event class, an Avro or proto schema record, or an AsyncAPI message, that **Message type** is the Interface that Units publish and consume. The **Topic** it travels on is routing, recorded beside it. Ecosystems that name no message type, such as untyped JSON on a broker, fall back to the Topic as the Interface. Publishes / Consumes Relationships join Units on the Message type when both sides name it, else on the Topic.

The Topic is a poor identity where typed messages are the norm. A Spring consumer's Topic usually comes from a constant or external configuration that source does not resolve, one Topic can carry several message types, and a type can move between Topics. The message type, by contrast, is what both the publishing call site and the listener's payload parameter name in source. An earlier organisation-scale scanner (see ADR-0015) matched 596 produced message types into 513 cross-Repository event couplings this way.

Deployment configuration evidences a Publishes / Consumes Relationship on its own only when it names a Topic **with a direction**, such as a per-service topic ACL with read and write lists. Such a Relationship is Inferred. Broker-level hints, such as compose `depends_on` to a broker image or a broker env var name, never create a Relationship, because they name no Topic and no direction. When source evidence exists, configuration only confirms it, or flags a mismatch beside it; it never overrides or removes it.

## Considered Options

- **Topic only, message type as a note**: keeps the first glossary. But it misses a shared Topic carrying many types, and every Topic that only configuration names. Rejected.
- **Topic and Message type both as linked Interfaces**: most precise, but doubles the model and view work for little gain over routing as an attribute. Rejected for now.
- **Configuration never creates a Relationship on its own**: the earlier scanner's rule. But stacks with no source Extractor would lose their only Topic signal. Rejected.

## Consequences

Design §5's "Publishes / Consumes ... are Inferred from Deployment config (compose depends_on ...) and broker env var names; the publish-versus-consume direction is not inferred" is superseded. Broker-level hints become Deployment facts only. ADR-0004's shallow Deployment stage still reports only Topic names. A Topic's direction from configuration enters only through a Convention rule kind for topic ACL files (ADR-0015), never by deepening a Deployment Extractor. A JVM messaging Extractor reports publish sites it cannot resolve as Unresolved uses rather than dropping them.
