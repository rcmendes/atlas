---
title: Map view shows Entry points grouped under Interfaces
status: done
key: ATLAS-105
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
  target: atlas-fxkeyd
- type: blocks
  target: atlas-7yv9c6
parent: atlas-fhez64
verification: go test ./internal/adapters/mapview with Chrome present
repository: atlas
reporter: rodrigomendes
source_key: bedrock:entry-points-links:11-mapview-entry-points
properties:
  touches:
    paths:
    - internal/adapters/mapview
created_at: 2026-12-13T15:16:17.907067Z
updated_at: 2026-12-13T21:45:19.827216Z
resolved_at: 2026-12-13T21:45:19.827216Z
---

## What to build
Delivers US-15. The detail pane groups Entry points under their Interface; links open in a new tab with `noopener noreferrer`, only for http(s) URLs; long groups start collapsed; an Entry point with no link is plain text. Names render as text, never HTML. Adds a chromedp Go test (skips with a message where Chrome is absent) over a committed neutral Map fixture shaped like a Rust modular-monolith API with OpenAPI operations across Components, a geo Service unit, App and Library units, a knowledge Repository and one Repository on an unknown host. The drawer is designed with the ui-ux-pro-max skill.

## Acceptance criteria
- [ ] Entry points appear grouped under their Interface, long groups collapsed
- [ ] Links open in a new tab with `noopener noreferrer`; non-http(s) URLs get no anchor
- [ ] An operation named `<img src=x onerror=alert(1)>` renders as text
- [ ] An Entry point with no URL shows as plain text
- [ ] The chromedp test passes where Chrome is installed and skips with a message where it is not
- [ ] The committed fixture holds no Teramigo names, hosts, operations or Requirement IDs
