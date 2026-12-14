---
title: Record skipped path groups in the Map
status: done
key: ATLAS-86
resolution: completed
type: task
priority: medium
labels:
- edge:merge
- kind:agent
links:
- type: blocks
  target: atlas-abvsxh
parent: atlas-n1mhgh
checkpoint:
  by: impl-86
  at: 2026-12-12T23:37:29.927372Z
  progress: groups recorded @1f7647a
  next: submit
verification: 'Scan a fixture with vendor/ and an exclude entry twice: groups listed, outputs identical.'
repository: atlas
reporter: rodrigomendes
source_key: bedrock:non-source-files:02-skipped-path-groups
properties:
  evidence:
    items:
    - at: 2026-12-12T23:37:30.085568+00:00
      by: impl-86
      commands:
      - go test ./...
      commit: 1f7647a
      exit_code: 0
      files:
      - internal/cli/skipdeps_test.go
      - internal/core/mapmeta.go
      - internal/mapwriter/layout.go
      - internal/scan/scan.go
      kind: agent
      note: no ticket checks
  orbit:
    review:
      reviewed_at: 2026-12-12T23:38:49.678620+00:00
      reviewed_by: merger
      reviewed_kind: agent
      rounds: 1
      submitted_at: 2026-12-12T23:37:30.085568+00:00
      submitted_by: impl-86
      submitted_kind: agent
      verdict: approve
  touches:
    paths:
    - internal/scan
    - internal/core
    - internal/mapwriter
created_at: 2026-12-12T23:26:42.332968Z
updated_at: 2026-12-12T23:38:49.678620Z
resolved_at: 2026-12-12T23:38:49.678620Z
---

## What to build
Satisfies US-04, US-05 and US-06. Each scan writes, per *Repository*, its *Skipped path groups* with the rule that hid each (dependency folder, spikes, examples, fixtures or `exclude`), as folders or `exclude` entries and never as files.

## Acceptance criteria
- [ ] The *Map* lists each *Skipped path group* of a *Repository* with its rule
- [ ] No individual skipped file is recorded
- [ ] Two scans of an unchanged *Repository* write identical Map files
- [ ] `go test ./...` passes
