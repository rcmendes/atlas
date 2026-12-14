---
title: 'Split cli.go: scan use case and composition root'
status: done
key: ATLAS-25
resolution: completed
type: sub-task
priority: medium
labels:
- enhancement
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-25
  at: 2026-12-09T19:35:35.419381Z
  progress: refactor done and integration tip merged; go build/vet/test green @3337970
  next: orchestrator merges ticket branch into integration
verification: cli.go shrinks to dispatch/composition; scan use case and adapter wiring live in their own files; atlas scan/enrich/install behave identically (existing tests pass unchanged).
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-09T19:07:30.981655Z
updated_at: 2026-12-11T21:46:07.527409Z
resolved_at: 2026-12-09T19:35:56.825894Z
---

From the final code review. internal/cli/cli.go (~370 lines) mixes dispatch, enrich commands, the scan flow and wiring of ~15 adapters. Extract a scan use case out of cli and a composition root for adapter wiring; move rootDocs/glossaryOf next to the data they read. No behaviour change.