---
title: Map view Requirement rows link to the tracker with their hint
status: done
key: ATLAS-106
resolution: completed
type: task
priority: medium
labels:
- edge:merge
- kind:agent
links:
- type: blocks
  target: atlas-dbhkfv
- type: blocks
  target: atlas-dqtmf8
parent: atlas-fhez64
verification: chromedp test over the fixture
repository: atlas
reporter: rodrigomendes
source_key: bedrock:entry-points-links:12-mapview-requirements
properties:
  touches:
    paths:
    - internal/adapters/mapview
created_at: 2026-12-13T15:16:17.928408Z
updated_at: 2026-12-13T21:48:54.370101Z
resolved_at: 2026-12-13T21:48:54.370101Z
---

## What to build
Delivers US-16. Each Requirement in the Map view opens its tracker item in a new tab and shows its pull request hint; the dead read of a Requirement title goes away. A Requirement with no URL is plain text.

## Acceptance criteria
- [ ] A Requirement with a URL is an anchor in a new tab with `noopener noreferrer`, showing its hint
- [ ] Without a URL it is plain text
- [ ] The hint renders as text
- [ ] The chromedp test covers rows with and without hints
