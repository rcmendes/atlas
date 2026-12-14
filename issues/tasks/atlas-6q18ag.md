---
title: Domain fields for Entry point links and contract Interfaces
status: done
key: ATLAS-95
resolution: completed
type: task
priority: medium
labels:
- kind:agent
parent: atlas-fhez64
verification: go test ./... passes; reading a pre-change map.json fixture succeeds
repository: atlas
reporter: rodrigomendes
source_key: bedrock:entry-points-links:01-domain-fields
properties:
  touches:
    paths:
    - internal/domain
    - internal/adapters/mapview/assets
    - internal/mapwriter
created_at: 2026-12-13T15:16:17.694603Z
updated_at: 2026-12-13T15:22:03.127053Z
resolved_at: 2026-12-13T15:22:03.127053Z
---

## What to build
Prefactoring. Adds the optional domain fields every later ticket fills: gRPC and GraphQL Interface kinds, a source line on facts, an Entry point's Interface reference and URL, the `operation` Entry point kind, a Requirement URL and hint, and a Repository web base. Checks every place that switches on Interface kind (Map view, atlas skill Playbooks, Relationship derivation) and makes them handle the new kinds without error.

## Acceptance criteria
- [ ] All new fields are optional; a Map written before this change reads without error
- [ ] An older `map.json` round-trips byte-identical
- [ ] Code that switches on Interface kind handles `gRPC` and `GraphQL` without error or wrong grouping
- [ ] `go test ./...` passes
