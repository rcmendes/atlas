---
title: /atlas-enrich writes to an in-Repository Map from the default branch only
status: done
key: ATLAS-55
resolution: completed
type: story
priority: medium
links:
- type: blocks
  target: atlas-2nh09z
parent: atlas-p5bwxb
checkpoint:
  by: impl-ATLAS-55
  at: 2026-12-10T11:19:49.546746Z
  progress: done, tests green
repository: atlas
reporter: rodrigomendes
source_key: maphome:enrich
created_at: 2026-12-10T00:52:32.154286Z
updated_at: 2026-12-11T21:43:26.705005Z
resolved_at: 2026-12-10T11:20:28.320427Z
---

## What to build

`/atlas-enrich` writes Unit profiles to whichever Map the skill's lookup found. For an in-Repository Map it runs only on a clean checkout of the host's default branch, then commits the Map folder and pushes, so its commits never collide with the nightly scan's.

## Acceptance criteria

- [ ] `/atlas-enrich` uses the same Map lookup as the skill (local `.atlas/` first, then the Workspace list).
- [ ] For an in-Repository Map, it refuses on any branch other than the default branch, or with uncommitted changes, and says why.
- [ ] It commits only files inside the Map folder and pushes to the default branch.
- [ ] Map repository and local-only behaviour are unchanged.

## Design (ADR-0006, docs/design.md §9–10)

A Workspace is usually one product, and each Workspace has one Map. A Map home is a git repository plus a folder:
- **Map repository**: a git repository holding only Maps, one folder per Workspace (today's model).
- **In-Repository Map**: a folder (`.atlas/` by default, configurable) at the root of any Repository of the Workspace, holding that one Workspace's files directly (`workspace.yaml`, `INDEX.md`, `units/`, `repositories/`, `domains/`, `map.json`). This is the default for mono-repo products (eztally, exatiq, lumiquo, koinkids). A multi-repo product (teramigo) may also use it, for example in its Knowledge repository.

If ADR-0006 is not on `main` yet, this section is the spec.