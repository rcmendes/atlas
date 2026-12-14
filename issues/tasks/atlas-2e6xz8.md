---
title: OpenAPI Interfaces and matching
status: done
key: ATLAS-8
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-629a3q
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-8
  at: 2026-12-09T17:37:13.605752Z
  progress: all criteria implemented, tests green @c0b8ce046763c98712f808bb3763c613bde60f1c
  next: report
reporter: rodrigomendes
source_key: ATLAS-1:openapi
created_at: 2026-12-09T17:17:03.160946Z
updated_at: 2026-12-11T21:46:05.057651Z
resolved_at: 2026-12-09T17:40:06.392623Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

Units that publish an OpenAPI document provide an HTTP Interface. Used Interfaces are matched to providers by contract first, then by base-URL and env-var-name heuristics (marked Inferred), producing Calls. Anything unmatched becomes an Unresolved use.

## Acceptance criteria

- [ ] An OpenAPI file yields a provided HTTP Interface on its Unit
- [ ] A consumer referencing an env var or base URL that names a provider is matched as an Inferred Calls Relationship
- [ ] Only names are recorded, never config values
- [ ] Unmatched uses are listed as Unresolved uses
- [ ] Covered by Extractor fixture tests and a CLI test with a provider and a consumer Repository
