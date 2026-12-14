---
title: Consolidate git execution and folder/origin helpers
status: in_progress
key: ATLAS-93
type: task
priority: low
parent: atlas-hn21vd
checkpoint:
  by: claude-93
  at: 2026-12-12T23:50:00.949522Z
  progress: 'review fix: single exec constructor @f95a43c'
  next: ready for merge
repository: atlas
assignee:
  name: claude-93
  kind: agent
lease:
  claimed_at: 2026-12-12T23:45:31.120331Z
  lease_until: 2026-12-13T00:16:03.788729Z
reporter: rodrigomendes
created_at: 2026-12-12T23:41:10.595403Z
updated_at: 2026-12-12T23:50:00.949522Z
---

## Problem
Running git is implemented four times with different behaviour: `gitrepo.git` (stdout only), `maprepo.git` (combined output, error text keeps stderr), `bootstrap.gitOutput` (untrimmed), `cli.scanGit` (15 call sites). The same-folder comparison exists three times (`bootstrap.samePath`, `maprepo.sameDir`, `cli.sameFolder`; only the first makes paths absolute), the top-level check twice, and the origin lookup three times. `remoteIdentity` lives in cli beside Repository naming in domain.

## Direction
- One internal git module: run, top-level, origin, remote identity, clone, same folder. The adapters and cli call it; cli stops shelling out.
- Not a port: tests already use real git fixtures, so one adapter would be a hypothetical seam.
- git only. `gh` (ghpr, publish's `gh repo create`) stays out of scope.
- Keep every caller's current error handling; unify error text so stderr is never lost.

## Acceptance
- One exec wrapper and one same-folder helper remain.
- `go test ./...` unchanged and green.
