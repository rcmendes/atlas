---
title: Complete Map layout
status: done
key: ATLAS-11
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-e0k8b0
parent: atlas-jfwcqp
reporter: rodrigomendes
source_key: ATLAS-1:map-layout
created_at: 2026-12-09T17:17:03.246306Z
updated_at: 2026-12-11T21:46:05.446896Z
resolved_at: 2026-12-09T17:42:35.519357Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

The Map gains its full layout: Repository and Domain pages, Components inline in the Map index, aliases for moved keys, and deterministic output so an unchanged Workspace re-scans with no diff.

## Acceptance criteria

- [ ] `repositories/<name>.md` lists Units held, default branch, last scanned SHA, owners and Deployments, and links to the Repository's own AGENTS.md/README
- [ ] `domains/<domain>.md` lists each Domain's Components and Units
- [ ] `INDEX.md` shows each Unit's Components inline
- [ ] A moved Unit or Component keeps its old key as an alias
- [ ] Re-scanning an unchanged fixture produces byte-identical output
