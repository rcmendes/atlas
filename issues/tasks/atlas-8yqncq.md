---
title: API-mode Enrichment
status: done
key: ATLAS-15
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-c4173z
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-15
  at: 2026-12-09T17:49:26.589251Z
  progress: done, tests green @4cd21b4
reporter: rodrigomendes
source_key: ATLAS-1:enrich-api
created_at: 2026-12-09T17:17:03.350385Z
updated_at: 2026-12-11T21:46:06.041906Z
resolved_at: 2026-12-09T17:50:13.792415Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

Enrichment can run headless using a provider set in `workspace.yaml`, writing Unit profiles through the same validated path as Agent mode.

## Acceptance criteria

- [ ] The provider and model are configured in `workspace.yaml`; the API key comes from the environment
- [ ] Only missing and Stale unit profiles are written
- [ ] Output goes through the same schema and secret checks as `enrich apply`
- [ ] The provider sits behind a port; tests use a fake provider
