---
title: 'Local list of Workspaces: atlas install --map <url|dir> [--path]'
status: done
key: ATLAS-54
resolution: completed
type: story
priority: medium
links:
- type: blocks
  target: atlas-2nh09z
parent: atlas-p5bwxb
checkpoint:
  by: impl-ATLAS-54
  at: 2026-12-10T11:21:31.715574Z
  progress: implemented, tests green @34ebe6b
  next: submit evidence
repository: atlas
reporter: rodrigomendes
source_key: maphome:registry
created_at: 2026-12-10T00:52:32.154264Z
updated_at: 2026-12-11T21:43:26.937349Z
resolved_at: 2026-12-10T11:22:20.311598Z
---

## What to build

`atlas install --map <git-url|dir> [--path <folder>]` adds a Workspace to `~/.atlas/workspaces.yaml`, so the skill finds a Map kept outside the current Repository: a Map repository, or a Map hosted in another Repository of the Workspace (teramigo's `teramigo-hub`).

## Acceptance criteria

- [ ] `install --map` reads that Map's `workspace.yaml` and records the Workspace's Repository remotes with the Map home (URL or local folder, plus `--path`, default the Workspace name). Re-running it refreshes the entry.
- [ ] When there is no local `.atlas/`, the skill looks the current Repository's `origin` up in the list, clones or pulls the Map home into `~/.atlas/<workspace>/` and reads `<clone>/<path>`. (shortcut: whole-repository clone; sparse checkout later if heavy.)
- [ ] A local `.atlas/` always wins over the list.
- [ ] When several Workspaces match, the skill names them and asks which one; when none matches, it says so and stops.
- [ ] A local folder works in place of a URL (no clone or pull), keeping local-only Maps working.
- [ ] Verified against a Map repository and against a Map hosted in another Workspace Repository.

## Design (ADR-0006, docs/design.md §9–10)

A Workspace is usually one product, and each Workspace has one Map. A Map home is a git repository plus a folder:
- **Map repository**: a git repository holding only Maps, one folder per Workspace (today's model).
- **In-Repository Map**: a folder (`.atlas/` by default, configurable) at the root of any Repository of the Workspace, holding that one Workspace's files directly (`workspace.yaml`, `INDEX.md`, `units/`, `repositories/`, `domains/`, `map.json`). This is the default for mono-repo products (eztally, exatiq, lumiquo, koinkids). A multi-repo product (teramigo) may also use it, for example in its Knowledge repository.

If ADR-0006 is not on `main` yet, this section is the spec.