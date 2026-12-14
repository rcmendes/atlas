---
title: npm Extractor for Node and Bun, with workspaces
status: done
key: ATLAS-4
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-629a3q
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-4
  at: 2026-12-09T17:37:00.252617Z
  progress: npm extractor + tests green
reporter: rodrigomendes
source_key: ATLAS-1:npm
created_at: 2026-12-09T17:17:03.061743Z
updated_at: 2026-12-11T21:46:04.513373Z
resolved_at: 2026-12-09T17:37:44.441164Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

package.json Repositories (Node or Bun, with or without workspaces) are mapped into Units, Components, dependencies and Pins using the Internal/External rules already in the core.

## Acceptance criteria

- [ ] Single-package and workspace Repositories both yield the right Units and Components
- [ ] Internal packages (by prefix or git source) become Depends on with Pins; others are External libraries
- [ ] Bun and Node projects are both recognised
- [ ] Covered by Extractor fixture tests and one CLI test
