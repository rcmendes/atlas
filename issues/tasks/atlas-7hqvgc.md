---
title: Requirement history from pull requests
status: done
key: ATLAS-13
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-g9peqn
parent: atlas-jfwcqp
reporter: rodrigomendes
source_key: ATLAS-1:req-prs
created_at: 2026-12-09T17:17:03.296067Z
updated_at: 2026-12-11T21:46:05.707915Z
resolved_at: 2026-12-09T17:42:06.026428Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

When GitHub access is available (signed-in `gh` locally or a token in CI), Requirement IDs come from merged pull request descriptions, mapped to the files each merge changed, with commit messages as the fallback.

## Acceptance criteria

- [ ] With access, merged pull request descriptions are the primary source, recorded as source pull request
- [ ] Without access, the scan falls back to commit messages and says so
- [ ] GitHub access is behind a port so tests use a fake; no test calls GitHub
