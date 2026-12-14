---
title: Requirement hint from the first citing pull request
status: done
key: ATLAS-103
resolution: completed
type: task
priority: medium
labels:
- edge:merge
- kind:agent
links:
- type: blocks
  target: atlas-83nyay
parent: atlas-fhez64
verification: scan with a fake pull request reader
repository: atlas
reporter: rodrigomendes
source_key: bedrock:entry-points-links:09-requirement-pr-hint
properties:
  touches:
    paths:
    - internal/scan
    - internal/adapters/ghpr
    - internal/mapwriter
created_at: 2026-12-13T15:16:17.864449Z
updated_at: 2026-12-13T15:33:37.297650Z
resolved_at: 2026-12-13T15:33:37.297650Z
---

## What to build
Delivers US-13. Each Requirement row carries the title of the first pull request that cites it, from the pull request data the scan already reads, in `map.json` and the Unit markdown. A Requirement cited only by commits carries no hint. Atlas never contacts the tracker.

## Acceptance criteria
- [ ] A Requirement cited by a pull request carries that pull request's title as its hint
- [ ] One cited only by commits carries none
- [ ] The first citing pull request wins
- [ ] No network call is made to a tracker
