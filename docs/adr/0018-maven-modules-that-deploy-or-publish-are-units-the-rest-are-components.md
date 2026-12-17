# Maven modules that deploy or publish are Units; the rest are Components of their Unit

A multi-module Maven Repository typically holds a service module, a client library module, and several internal modules (core, common, persistence) that exist only to build the others. A module becomes a Unit when it deploys or publishes: a Service unit when it runs, a Library unit when other Repositories consume its published artifact. Every other module is a Component of the Unit whose build it serves.

This keeps Client libraries as their own Library units, so client-library see-through works: their users count as direct users of the service's API. Internal modules, which no other Repository consumes, do not crowd the Map index or the impact sets.

## Considered Options

- **The whole Repository is one Unit**: the granularity an earlier organisation-scale scanner used, and the one ADR-0016's figures were measured at. Rejected, because a service and its client library would collapse into one Unit and see-through would break.
- **Every module is a Unit**: the simplest rule, but it floods the Map index and inflates impact sets with modules no other Repository can reach.

## Consequences

ADR-0016's figures were measured one node per Repository and must be measured again at this granularity. External libraries attach to the module that declares them, then roll up to its Unit. When a published module is also deployed, it is a Service unit that provides a package Interface.
