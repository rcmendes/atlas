---
title: One CI template for both Map homes
status: done
key: ATLAS-56
resolution: completed
type: story
priority: medium
links:
- type: blocks
  target: atlas-j4tb9q
parent: atlas-p5bwxb
repository: atlas
reporter: rodrigomendes
source_key: maphome:ci
created_at: 2026-12-10T00:52:32.154307Z
updated_at: 2026-12-11T21:43:26.819803Z
resolved_at: 2026-12-10T02:24:47.684204Z
---

## What to build

The nightly CI workflow template (`templates/atlas-map.yml`) takes the Map home as input and works for both a Map repository and an in-Repository Map.

## Acceptance criteria

- [ ] For an in-Repository Map, the job runs in the host Repository's CI, checks itself out plus any other Repositories listed in `workspace.yaml` beside it, scans with the Map folder as `--workspace`, and commits the Map folder to the default branch with `[skip ci]`.
- [ ] For a Map repository, the behaviour is unchanged.
- [ ] A run with no fact changes makes no commit.
- [ ] Both setups are documented in the template's comments.

## Design (ADR-0006, docs/design.md §9–10)

A Workspace is usually one product, and each Workspace has one Map. A Map home is a git repository plus a folder:
- **Map repository**: a git repository holding only Maps, one folder per Workspace (today's model).
- **In-Repository Map**: a folder (`.atlas/` by default, configurable) at the root of any Repository of the Workspace, holding that one Workspace's files directly (`workspace.yaml`, `INDEX.md`, `units/`, `repositories/`, `domains/`, `map.json`). This is the default for mono-repo products (eztally, exatiq, lumiquo, koinkids). A multi-repo product (teramigo) may also use it, for example in its Knowledge repository.

If ADR-0006 is not on `main` yet, this section is the spec.