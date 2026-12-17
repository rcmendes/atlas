# Impact analysis follows Depends on transitively and runtime Relationships one hop

Impact analysis, both in the Playbook and in the Map view's "Show impact", follows **Depends on** and **Bundles** Relationships transitively, then adds the direct users over **Calls** and **Publishes / Consumes** of every Unit reached that way, one hop and no further. Users are walked separately from providers, never in one mixed walk, so a path cannot go forward to a shared Library unit and back out to its other users: those are siblings, not the blast radius.

The reason is measured, not assumed. The measurement used the 538 Maven Repositories found among the 1,505 Repositories of one JVM organisation: 284 services and 254 libraries, with each Repository counted as one node whatever its modules. On that map each Relationship kind is bounded on its own. From a service, the unbounded closure of users reaches a median of 0 nodes over Depends on alone and 2.5 over runtime Relationships alone. Mixed into one transitive closure, it reaches 491, which is 91% of the mapped Repositories, so it scopes nothing. The rule above reaches a median of 2 and a p90 of 28. A two-hop limit over all kinds reaches a median of 9.5 and a p90 of 85, and a p90 of 276 from Library units. A walk mixing both directions reaches 476 Units at two hops, against 96 when each direction is walked separately.

## Considered Options

- **Unbounded closure of users over every kind** (the first Map view): reaches 91% of a large organisation. Rejected.
- **A fixed two-hop limit over every kind** (the first Playbook text): simple, but an arbitrary cut. It is still wide from Library units and still misses deep build-time users. Rejected.

## Consequences

Starting from a platform Library unit still reaches most of the organisation, because most Units genuinely build on it. That is a true answer, not noise. The Playbook and Map view show who is reached through runtime Relationships separately from who is reached through Depends on. Client libraries stay see-through as before: their users count as direct users of the API they wrap. Design §10's "indirect users up to two hops", the Playbook's "Stop at two hops" and the Map view's unbounded "Show impact" closure are all superseded by this rule. The figures above count Repositories. Atlas counts Units, which can be finer, so the figures should be measured again once a Maven Extractor exists.
