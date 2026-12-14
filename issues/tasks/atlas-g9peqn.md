---
title: Requirement history from commit messages
status: done
key: ATLAS-12
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-629a3q
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-12
  at: 2026-12-09T17:37:14.429463Z
  progress: requirement history done, tests green @294b279
reporter: rodrigomendes
source_key: ATLAS-1:req-commits
created_at: 2026-12-09T17:17:03.269222Z
updated_at: 2026-12-11T21:46:05.575606Z
resolved_at: 2026-12-09T17:39:15.332002Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

Requirement IDs matching the pattern in `workspace.yaml` are read from default-branch commit messages and attached to the Units and Components whose files those commits changed.

## Acceptance criteria

- [ ] The ID pattern is configured in `workspace.yaml`
- [ ] Each Requirement is attached to the Units and Components whose paths the citing commits touched
- [ ] Each entry records its source as commit, and the Map marks the history as partial
- [ ] Covered by a CLI test on a fixture with IDs in commit subjects and bodies
