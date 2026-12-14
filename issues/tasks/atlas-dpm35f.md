---
title: 'atlas enrich: rewrite chosen or all Unit profiles on request'
status: done
key: ATLAS-49
resolution: completed
type: story
priority: medium
repository: atlas
reporter: rodrigomendes
source_key: enrich-force-rewrite
created_at: 2026-12-10T00:06:33.565022Z
updated_at: 2026-12-11T21:46:09.240588Z
resolved_at: 2026-12-10T16:18:32.672454Z
---

Seen on teramigo (2026-12-09). After `teramigo-hub` was added as the Knowledge repository, the scan stored 101 glossary terms, but every Unit profile had been written before the glossary existed. None are stale, so `atlas enrich pending` lists nothing and `/atlas-enrich` (and `atlas enrich run`) never rewrite them. Concrete cost: the `teramigo-api` profile names the Concept "Tenant", which the glossary marks as a term to avoid (use "Practice"). The only way to fix it was calling `atlas enrich apply` by hand per Unit.

Acceptance:
- `atlas enrich pending --all` lists every Unit with its context, and `--unit <key>` (repeatable) lists the chosen ones, whether or not their profile is missing or stale.
- `atlas enrich run` takes the same flags for API mode.
- `/atlas-enrich` and the enrich skill text mention them ("to rewrite everything, e.g. after the glossary changed, use --all").
- Decide whether a glossary change marks profiles stale by itself (design section 7 staleness rule says only Extracted facts count); record the decision.
- Descriptor-owned profiles are still never replaced.
