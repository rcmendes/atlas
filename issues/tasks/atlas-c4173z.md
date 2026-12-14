---
title: Unit profiles and Agent-mode Enrichment
status: done
key: ATLAS-14
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-2jsz9d
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-14
  at: 2026-12-09T17:47:27.256840Z
  progress: implemented, tests green
reporter: rodrigomendes
source_key: ATLAS-1:enrich-agent
created_at: 2026-12-09T17:17:03.325539Z
updated_at: 2026-12-11T21:46:05.830959Z
resolved_at: 2026-12-09T17:47:49.370361Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

Unit profiles become persistent state in the Map repository. `atlas enrich pending` lists Units whose Unit profile is missing or stale with the context an agent needs; `atlas enrich apply <unit>` takes a Unit profile as JSON on stdin and validates it against one schema.

## Acceptance criteria

- [ ] `enrich pending` returns JSON listing missing and Stale unit profiles with their context
- [ ] `enrich apply` validates against the Unit profile schema (purpose, Capabilities, Concepts, owning team, stack, one section per Component) and rejects invalid input
- [ ] A Unit profile that looks like it contains a secret is rejected
- [ ] Scans carry Unit profiles forward; a profile goes stale only when files under its Unit's path change and its Extracted facts change
- [ ] A Unit profile stated in a Descriptor is never overwritten
- [ ] Pending context includes the Knowledge repository's glossary terms so Concepts use the Workspace's vocabulary
- [ ] Stale unit profiles are flagged in the Map index
- [ ] Covered by CLI tests
