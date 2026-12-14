---
title: Record Root docs hashes in the Map
status: done
key: ATLAS-87
resolution: completed
type: task
priority: medium
labels:
- kind:agent
links:
- type: after
  target: atlas-xf476v
parent: atlas-n1mhgh
checkpoint:
  by: impl-87
  at: 2026-12-12T23:40:41.147022Z
  progress: hashes recorded @9a7e79e
  next: submit
verification: 'Scan a fixture with a README: hash present in the Repository record, content absent.'
repository: atlas
reporter: rodrigomendes
source_key: bedrock:non-source-files:03-root-docs-hashes
properties:
  evidence:
    items:
    - at: 2026-12-12T23:40:41.310573+00:00
      by: impl-87
      commands:
      - go test ./...
      commit: 9a7e79e
      exit_code: 0
      files:
      - internal/cli/skipdeps_test.go
      - internal/core/mapmeta.go
      - internal/ports/extractor.go
      - internal/scan/scan.go
      kind: agent
      note: no ticket checks
  orbit:
    review:
      reviewed_at: 2026-12-12T23:42:05.969141+00:00
      reviewed_by: merger
      reviewed_kind: agent
      rounds: 1
      submitted_at: 2026-12-12T23:40:41.310573+00:00
      submitted_by: impl-87
      submitted_kind: agent
      verdict: approve
  touches:
    paths:
    - internal/scan
    - internal/core
    - internal/mapwriter
    - internal/adapters/gitrepo
created_at: 2026-12-12T23:26:42.352031Z
updated_at: 2026-12-12T23:42:05.969141Z
resolved_at: 2026-12-12T23:42:05.969141Z
---

## What to build
Satisfies US-07. Each scan stores, per *Repository*, a hash of each of its *Root docs* next to their existing paths, and never their content.

## Acceptance criteria
- [ ] The *Map* records a hash for each of README and AGENTS.md when present
- [ ] No *Root docs* content is stored
- [ ] Two scans of an unchanged *Repository* write identical Map files
- [ ] `go test ./...` passes
