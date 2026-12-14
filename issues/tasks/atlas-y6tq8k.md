---
title: Enrichment never sees links and links never stale a profile
status: done
key: ATLAS-104
resolution: completed
type: task
priority: medium
labels:
- edge:merge
- kind:agent
links:
- type: blocks
  target: atlas-543w8e
- type: blocks
  target: atlas-1gk31j
- type: blocks
  target: atlas-fxkeyd
- type: blocks
  target: atlas-7yv9c6
- type: blocks
  target: atlas-83nyay
parent: atlas-fhez64
verification: two-scan staleness test and enrich pending output inspection
repository: atlas
reporter: rodrigomendes
source_key: bedrock:entry-points-links:10-enrichment-no-links
properties:
  touches:
    paths:
    - internal/enrich
    - internal/domain
    - internal/scan
created_at: 2026-12-13T15:16:17.885727Z
updated_at: 2026-12-13T21:39:24.897980Z
resolved_at: 2026-12-13T21:39:24.897980Z
---

## What to build
Delivers US-17, US-18, US-19. `atlas enrich pending` and `atlas enrich run` carry each Entry point's kind and name only, with no URL, line or Repository web base. The profile fingerprint stays kind plus name, so a new SHA, a changed line or a changed `requirements.url` leaves every Unit profile fresh. The first scan after the upgrade marks a Unit that gained contract Entry points as having a Stale unit profile once.

## Acceptance criteria
- [ ] `atlas enrich pending` output has no Entry point URL or line and no Repository web base
- [ ] Rescanning after a commit that changes only lines, the SHA or `requirements.url` leaves every Unit profile fresh
- [ ] The first scan with contract Entry points marks the Unit stale, and the scan after a rewrite leaves it fresh
- [ ] `atlas enrich run` input has the same omissions
