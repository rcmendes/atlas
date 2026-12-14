---
title: Skip dependency folders in the Repository view
status: done
key: ATLAS-85
resolution: completed
type: task
priority: medium
labels:
- kind:agent
parent: atlas-n1mhgh
checkpoint:
  by: impl-85
  at: 2026-12-12T23:34:09.468322Z
  progress: view-level skip done @7e3348d
  next: submit
verification: 'Run atlas scan via cli.Run on a fixture Repository with vendored specs: no Interface from them.'
repository: atlas
reporter: rodrigomendes
source_key: bedrock:non-source-files:01-view-level-skip
properties:
  evidence:
    items:
    - at: 2026-12-12T23:34:09.616956+00:00
      by: impl-85
      commands:
      - go test ./...
      commit: 7e3348d
      exit_code: 0
      files:
      - internal/adapters/cargo/cargo.go
      - internal/adapters/cargo/cargo_test.go
      - internal/adapters/docker/docker.go
      - internal/adapters/entrypoints/entrypoints.go
      - internal/adapters/gomod/gomod.go
      - internal/adapters/gomod/gomod_test.go
      - internal/adapters/httpuse/httpuse.go
      - internal/adapters/npm/npm.go
      - internal/adapters/npm/npm_test.go
      - internal/adapters/pub/pub.go
      - internal/adapters/pub/pub_test.go
      - internal/cli/skipdeps_test.go
      - internal/ports/extractor.go
      - internal/ports/filter.go
      - internal/ports/filter_test.go
      kind: agent
      note: no ticket checks
  orbit:
    review:
      reviewed_at: 2026-12-12T23:35:28.444269+00:00
      reviewed_by: merger
      reviewed_kind: agent
      rounds: 1
      submitted_at: 2026-12-12T23:34:09.616956+00:00
      submitted_by: impl-85
      submitted_kind: agent
      verdict: approve
  touches:
    paths:
    - internal/ports
    - internal/adapters
    - internal/scan
created_at: 2026-12-12T23:26:42.314416Z
updated_at: 2026-12-12T23:35:28.444269Z
resolved_at: 2026-12-12T23:35:28.444269Z
---

## What to build
Satisfies US-03, US-01, US-02 and US-11. A scan skips `node_modules`, `vendor` and `target` for every *Extractor* through the *Repository* view, and the skip reports which rule matched. An OpenAPI spec or a *Convention rule* match inside them produces no fact; a *Descriptor* inside a skipped folder is still read.

## Acceptance criteria
- [ ] An OpenAPI spec under `vendor/`, `node_modules/` and `target/` produces no *Interface*
- [ ] A file under a dependency folder matching a *Convention rule* produces no fact
- [ ] A *Descriptor* under a skipped folder is still read
- [ ] No *Extractor* calls the old per-*Extractor* dependency-folder helper
- [ ] The skip function reports the matching rule
- [ ] `go test ./...` passes
