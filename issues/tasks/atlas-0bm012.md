---
title: Flutter/pub Extractor
status: done
key: ATLAS-6
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-629a3q
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-6
  at: 2026-12-09T17:36:45.566080Z
  progress: pub extractor + tests green @1fac5aa
reporter: rodrigomendes
source_key: ATLAS-1:pub
created_at: 2026-12-09T17:17:03.109896Z
updated_at: 2026-12-11T21:46:04.777786Z
resolved_at: 2026-12-09T17:36:55.734273Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

pubspec.yaml Repositories are mapped into App and Library units with git and path dependencies and Pins.

## Acceptance criteria

- [ ] A Flutter app yields an App unit; a pub package yields a Library unit
- [ ] git and path dependencies on Internal Repositories become Depends on with Pins
- [ ] Covered by Extractor fixture tests and one CLI test
