---
title: Map the reference Workspace end to end
status: done
key: ATLAS-19
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-twy9ex
- type: blocks
  target: atlas-0bm012
- type: blocks
  target: atlas-90kj9c
- type: blocks
  target: atlas-d9w068
- type: blocks
  target: atlas-7hqvgc
- type: blocks
  target: atlas-azn3sk
parent: atlas-jfwcqp
reporter: rodrigomendes
source_key: ATLAS-1:reference-workspace
created_at: 2026-12-09T17:17:03.447513Z
updated_at: 2026-12-11T21:46:06.779439Z
resolved_at: 2026-12-09T18:56:45.264182Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

Run Atlas on the personal reference Workspace: scan it, run Agent-mode Enrichment, install the skill, and run the benchmark. Fix gaps that fit in this ticket and file the rest as new tickets. This is the v1 acceptance demo.

## Acceptance criteria

- [ ] The scan finds the expected Units, including Components inside the modular-monolith API, the bundled web export, the git-tag library with its differing Pins, and the pinned geo contract
- [ ] Agent-mode Enrichment writes Unit profiles grounded in the Knowledge repository's glossary
- [ ] The benchmark runs and its scores are recorded on this ticket
- [ ] Gaps found are fixed or filed as new tickets under ATLAS-1
