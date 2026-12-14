---
title: Report docs drift in enrich pending
status: done
key: ATLAS-88
resolution: completed
type: task
priority: medium
labels:
- edge:merge
- kind:agent
links:
- type: blocks
  target: atlas-zf9re1
parent: atlas-n1mhgh
checkpoint:
  by: impl-88
  at: 2026-12-12T23:44:24.220105Z
  progress: drift hint @9aac696
  next: submit
verification: 'Scan, write a profile, edit README, rescan: pending shows docs drift and the profile is not stale.'
repository: atlas
reporter: rodrigomendes
source_key: bedrock:non-source-files:04-docs-drift-hint
properties:
  evidence:
    items:
    - at: 2026-12-12T23:44:24.370518+00:00
      by: impl-88
      commands:
      - go test ./...
      commit: 9aac696
      exit_code: 0
      files:
      - internal/cli/enrich_test.go
      - internal/core/profiles.go
      - internal/enrich/enrich.go
      kind: agent
      note: no ticket checks
  orbit:
    review:
      reviewed_at: 2026-12-12T23:45:44.155872+00:00
      reviewed_by: merger
      reviewed_kind: agent
      rounds: 1
      submitted_at: 2026-12-12T23:44:24.370518+00:00
      submitted_by: impl-88
      submitted_kind: agent
      verdict: approve
  touches:
    paths:
    - internal/core
    - internal/enrich
    - internal/cli
created_at: 2026-12-12T23:26:42.369023Z
updated_at: 2026-12-12T23:45:44.155872Z
resolved_at: 2026-12-12T23:45:44.155872Z
---

## What to build
Satisfies US-08, US-09 and US-10. A stored *Unit profile* keeps the *Root docs* hashes from when it was written. `atlas enrich pending` reports *Docs drift* as its own reason when they differ. A docs change never makes the *Unit profile* stale and Atlas reads no prose content. A profile with no stored hash gets no hint and no error.

## Acceptance criteria
- [ ] After a README edit, `enrich pending` reports *Docs drift* for that *Repository*'s *Unit profiles*
- [ ] Those profiles are not marked stale
- [ ] A *Unit profile* written before this change gives no hint and no error
- [ ] `go test ./...` passes
