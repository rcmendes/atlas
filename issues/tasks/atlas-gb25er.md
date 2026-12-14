---
title: Unit markdown lists Entry points grouped under their Interface
status: done
key: ATLAS-98
resolution: completed
type: task
priority: medium
labels:
- edge:merge
- kind:agent
links:
- type: blocks
  target: atlas-543w8e
parent: atlas-fhez64
verification: scan a fixture and read the Unit markdown
repository: atlas
reporter: rodrigomendes
source_key: bedrock:entry-points-links:04-unit-markdown-entry-points
properties:
  touches:
    paths:
    - internal/mapwriter
created_at: 2026-12-13T15:16:17.758256Z
updated_at: 2026-12-13T15:45:26.802101Z
resolved_at: 2026-12-13T15:45:26.802101Z
---

## What to build
Delivers US-14. The Unit markdown lists every Entry point, one line each, grouped under its Interface, with its link; command Entry points sit in their own group. Names are written as code spans, and no cap applies.

## Acceptance criteria
- [ ] Every Entry point appears once, under its Interface, with its link
- [ ] Commands are in their own group
- [ ] Names are code spans, so a crafted name cannot inject markdown
- [ ] An Interface with 300 operations lists 300 lines
