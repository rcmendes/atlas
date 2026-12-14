---
title: Go modules Extractor
status: done
key: ATLAS-5
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-629a3q
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-5
  at: 2026-12-09T17:37:20.927769Z
  progress: Go modules Extractor + CLI test green @3d8b7c8
reporter: rodrigomendes
source_key: ATLAS-1:go
created_at: 2026-12-09T17:17:03.085120Z
updated_at: 2026-12-11T21:46:04.646473Z
resolved_at: 2026-12-09T17:38:09.439372Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

go.mod Repositories are mapped into Units and dependencies, including replace directives and Internal module paths.

## Acceptance criteria

- [ ] A Go module yields a Unit; `main` packages mark a Service or Tool unit signal
- [ ] Internal module paths and replace directives resolve to the providing Unit with a Pin
- [ ] Covered by Extractor fixture tests and one CLI test
