---
title: Benchmark for Discovery quality
status: done
key: ATLAS-18
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-7hqvgc
- type: blocks
  target: atlas-c4173z
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-18
  at: 2026-12-09T17:49:01.935468Z
  progress: benchmark cases/hide/score done, tests green
reporter: rodrigomendes
source_key: ATLAS-1:benchmark
created_at: 2026-12-09T17:17:03.421171Z
updated_at: 2026-12-11T21:46:06.625007Z
resolved_at: 2026-12-09T17:49:29.262848Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

A benchmark command builds cases from past Requirements and the Repositories and Components they touched, and scores Discovery answers produced by an agent on what they found and what they wrongly added. The scored Requirement is hidden from Requirement history while scoring.

## Acceptance criteria

- [ ] Cases are built from Requirement history with the touched Repositories and Components as ground truth
- [ ] Discovery answers are read from a file the agent produces; the command scores found and wrongly added items
- [ ] The Requirement being scored is hidden from Requirement history
- [ ] Covered by a CLI test on a fixture with Requirement IDs
