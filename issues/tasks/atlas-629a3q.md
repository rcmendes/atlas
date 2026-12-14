---
title: Cargo workspaces, Components and cross-Repository dependencies
status: done
key: ATLAS-3
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-0ykm9n
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-3
  at: 2026-12-09T17:33:24.169879Z
  progress: all criteria implemented, tests green @834ca815cf73e6b9e4dd4e7a9a02fd94d7c43a78
  next: none
reporter: rodrigomendes
source_key: ATLAS-1:cargo-workspaces
created_at: 2026-12-09T17:17:03.036106Z
updated_at: 2026-12-11T21:46:04.380472Z
resolved_at: 2026-12-09T17:33:38.221037Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

Cargo workspace members become Components inside their Unit, and path and git dependencies between Repositories become Depends on Relationships with Pins. Internal vs External classification is added to the merge core so later Extractors reuse it.

## Acceptance criteria

- [ ] Workspace members become Components keyed by Unit key plus path
- [ ] A git dependency with a tag on an Internal Repository yields Depends on with the tag as its Pin
- [ ] Internal is decided by name prefix or internal git organisation from `workspace.yaml`
- [ ] External libraries are recorded by name and Pin only and are never scanned
- [ ] A dependency that looks Internal but has no provider in the Workspace is listed as an Unresolved use
- [ ] Covered by Extractor tests (workspace, path dep, git dep) and a CLI test with two Repositories
