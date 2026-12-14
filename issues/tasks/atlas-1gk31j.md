---
title: Descriptor entry_points and uses
status: done
key: ATLAS-99
resolution: completed
type: task
priority: medium
labels:
- edge:merge
- kind:agent
links:
- type: blocks
  target: atlas-543w8e
- type: after
  target: atlas-gb25er
parent: atlas-fhez64
verification: descriptor tests and a scan over a fixture with both keys
repository: atlas
reporter: rodrigomendes
source_key: bedrock:entry-points-links:05-descriptor-entry-points-uses
properties:
  touches:
    paths:
    - internal/adapters/descriptor
    - internal/scan
created_at: 2026-12-13T15:16:17.779551Z
updated_at: 2026-12-13T15:42:47.557967Z
resolved_at: 2026-12-13T15:42:47.557967Z
---

## What to build
Delivers US-08, US-09. A Unit's Descriptor lists `entry_points` (name, path, optional line), which appear as command Entry points with no Interface and a URL, and `uses` (contract paths), which make the Unit a user of that Interface instead of its provider and add no Entry points. Existing Descriptors stay valid.

## Acceptance criteria
- [ ] A Descriptor entry appears as a command Entry point with no Interface and a URL
- [ ] A contract under `uses` gives a use of that Interface, no provided Interface and no Entry points
- [ ] Without `uses`, a Unit provides every contract file under its path
- [ ] A Descriptor without the new keys parses as before
