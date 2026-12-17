# Impact analysis follows Depends on transitively and runtime Relationships one hop

Impact analysis, both in the Playbook and in the Map view's "Show impact", follows **Depends on** and **Bundles** Relationships transitively, then adds the direct users over **Calls** and **Publishes / Consumes** of every Unit reached that way, one hop and no further. Users are walked separately from providers, never in one mixed walk, so a path cannot go forward to a shared Library unit and back out to its other users: those are siblings, not the blast radius.

The reason is measured, not assumed. The measurement used the 538 Maven Repositories found among the 1,505 Repositories of one JVM organisation: 284 services and 254 libraries, with each Repository counted as one node whatever its modules. On that map each Relationship kind is bounded on its own. From a service, the unbounded closure of users reaches a median of 0 nodes over Depends on alone and 2.5 over runtime Relationships alone. Mixed into one transitive closure, it reaches 491, which is 91% of the mapped Repositories, so it scopes nothing. The rule above reaches a median of 2 and a p90 of 28. A two-hop limit over all kinds reaches a median of 9.5 and a p90 of 85, and a p90 of 276 from Library units. A walk mixing both directions reaches 476 Units at two hops, against 96 when each direction is walked separately.

## Considered Options

- **Unbounded closure of users over every kind** (the first Map view): reaches 91% of a large organisation. Rejected.
- **A fixed two-hop limit over every kind** (the first Playbook text): simple, but an arbitrary cut. It is still wide from Library units and still misses deep build-time users. Rejected.

## Consequences

Starting from a platform Library unit still reaches most of the organisation, because most Units genuinely build on it. That is a true answer, not noise. The Playbook and Map view show who is reached through runtime Relationships separately from who is reached through Depends on. Client libraries stay see-through as before: their users count as direct users of the API they wrap. Design §10's "indirect users up to two hops", the Playbook's "Stop at two hops" and the Map view's unbounded "Show impact" closure are all superseded by this rule. The figures above count Repositories. Atlas counts Units, which can be finer, so the figures should be measured again once a Maven Extractor exists.

## Re-measurement at Unit granularity (partial), 2026-12-17

The figures above were measured again at Unit granularity on a smaller sample. The result is partial evidence: it neither confirms nor revises the rule.

**Sample.** 36 Maven Repositories, about 7% of the original 538, scanned with the Maven Extractor at Unit granularity. The Map holds 77 Units: 26 Service units and 51 Library units. It holds 178 **Depends on** Relationships and no runtime Relationships (no **Calls**, **Publishes / Consumes**, **Wraps** or **Bundles**).

**Reach under the rule.** Units reached from each start Unit, the start Unit excluded. The median is the mean of the middle two values; the p90 is nearest-rank.

| Unit kind | n | Median | p90 | Max |
|---|---|---|---|---|
| Service unit | 26 | 0 | 0 | 2 |
| Library unit | 51 | 1 | 13 | 33 |

25 of the 26 Service units reach nothing, because only one Service unit is depended on. The largest Library unit reach, 33 Units, is 43% of the Map.

**Alternatives.** A two-hop limit over users gives the same figures as the rule. A two-hop limit walking both directions gives, as median / p90 / max, 5.5 / 14 / 37 from Service units and 3 / 18 / 33 from Library units.

**Map index size.** For 77 Units, `INDEX.md` is 72,123 bytes and `map.json` is 5,999,309 bytes. The scan took about 20 minutes of wall-clock time, dominated by system time.

**Verdict.** The rule is neither confirmed nor revised. Service reach is not exercised: the sample has almost no Service-to-Service **Depends on** and no runtime Relationships. Library reach shows the same long tail described above, at 43% of the map rather than 91%. Still unknown: reach once runtime Relationships are present, whether their absence is a limitation of the Extractor or a property of the sample, and the figures at organisation scale.

**For whoever measures again.** A JVM Workspace needs `internal.prefixes` set to the Maven group id prefix of its own code. Without it every internal dependency is an **External library** and **Depends on** is empty. The rule exists only in the Map view's JavaScript, so this measurement used a Go port of it.
