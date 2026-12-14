---
title: Domains from the Knowledge repository's product areas
status: done
key: ATLAS-47
resolution: completed
type: bug
priority: medium
repository: atlas
reporter: rodrigomendes
source_key: knowledge-product-area-domains
created_at: 2026-12-09T23:56:19.816049Z
updated_at: 2026-12-11T21:46:08.991312Z
resolved_at: 2026-12-10T01:02:01.507614Z
---

Design section 7 says "Domains come from their product areas when present" (read from Knowledge repositories). The code does not do this: Domains are set only from `.atlas.yaml` Descriptors (`internal/adapters/descriptor/descriptor.go`; merged in `internal/core/merge.go`). Knowledge repositories only feed the glossary.

Seen on teramigo (2026-12-09): with `teramigo-hub` listed under `knowledge:`, the scan read 101 glossary terms but every Unit still shows `Domain: -` and `domains/` is empty, although the hub has product areas under `docs/product/areas/` (account, catalog, customers, discovery-portal, financial, records, scheduling).

Decide one of:
1. Implement it: read product areas from Knowledge repositories and attach Domains to Units/Components. Needs a rule for the mapping (name match against Component paths such as `crates/scheduling`? Enrichment proposing Domains as Inferred?).
2. Change the design: Domains come only from Descriptors, and say so in design section 7, the README and the skill.

Either way the Unit page and INDEX should not imply Domains will appear without a Descriptor.
