# Build Atlas instead of adopting GitNexus, graphify or codegraph

Atlas must serve work use as well as personal use, and what it must produce is a map of Software units, their Unit profiles and the Interfaces linking them across Repositories. We are building our own tool rather than adopting an existing one: none of the three candidates models a service, library or tool as a node, and only GitNexus links Repositories, but its PolyForm Noncommercial license rules it out for the work scenario without a paid license.

## Considered Options

- **GitNexus**: the closest fit. Its open-source code has repository groups, contract matching for HTTP, gRPC, GraphQL, topics and libraries, and package-manifest extractors. Rejected for its license. We borrow its ideas (contract matching, per-ecosystem manifest extractors), not its code.
- **graphify** (MIT/Apache): one graph per folder. Merging graphs prefixes node IDs per repo, so a library shared by two Repositories stays two nodes.
- **codegraph** (MIT): strong symbol-level graph and impact analysis, but its links between tiers stay inside one project.

## Consequences

Atlas works at the Unit, Component and Interface level. For symbol-level detail inside a Repository, agents use that Repository's own tooling (codegraph, LSP, grep); Atlas does not rebuild it. If a commercial GitNexus license becomes available, revisit this: a thin Atlas layer on top of GitNexus's graph would then be an option.
