---
title: OpenAPI operations as Entry points with file and line
status: done
key: ATLAS-96
resolution: completed
type: task
priority: medium
labels:
- edge:merge
- kind:agent
links:
- type: blocks
  target: atlas-6q18ag
parent: atlas-fhez64
verification: 'atlas scan over a fixture with an OpenAPI file: map.json holds the operations'
repository: atlas
reporter: rodrigomendes
source_key: bedrock:entry-points-links:02-openapi-entry-points
properties:
  touches:
    paths:
    - internal/adapters/openapi
    - internal/scan
    - internal/mapwriter
created_at: 2026-12-13T15:16:17.716987Z
updated_at: 2026-12-13T15:27:57.219308Z
resolved_at: 2026-12-13T15:27:57.219308Z
---

## What to build
Delivers US-01, US-04, US-10. `atlas scan` lists each OpenAPI operation (`GET /orders/{id}`) as an `operation` Entry point under the Unit's HTTP Interface, with its file and line, ordered by Interface, file, line, and owned by the Component whose path holds the contract file. HTTP Interface names and kinds stay as today, so Relationships do not change. A malformed file is skipped with a warning naming it. A contract in a skipped path is not read.

## Acceptance criteria
- [ ] An OpenAPI file with 3 operations gives 3 `operation` Entry points under the HTTP Interface in `map.json`, each with file and line
- [ ] An Entry point inside a Component's path belongs to that Component
- [ ] Existing HTTP Interface names and Relationships are unchanged
- [ ] A malformed contract is skipped with a warning naming the file and the scan goes on
- [ ] Two scans of the same SHAs give byte-identical `map.json`
