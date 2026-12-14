---
title: Single binary and CI workflow template
status: done
key: ATLAS-17
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-8yqncq
parent: atlas-jfwcqp
reporter: rodrigomendes
source_key: ATLAS-1:binary-ci
created_at: 2026-12-09T17:17:03.398391Z
updated_at: 2026-12-11T21:46:06.439452Z
resolved_at: 2026-12-09T18:07:47.086038Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

Atlas ships as one binary built with `bun build --compile`, and a CI workflow template scans nightly and on manual dispatch, runs API-mode Enrichment when a key is set, and commits the Map directly.

## Acceptance criteria

- [ ] `bun build --compile` produces a working binary that passes the CLI tests
- [ ] The workflow template scans default branches, runs API-mode Enrichment only when a key is configured, and commits the Map to the default branch
- [ ] The template is documented for a Map repository with one folder per Workspace
