---
title: atlas init inside a mono-repo writes .atlas/workspace.yaml
status: done
key: ATLAS-52
resolution: completed
type: story
priority: medium
links:
- type: blocks
  target: atlas-j4tb9q
- type: blocks
  target: atlas-s783hd
parent: atlas-p5bwxb
checkpoint:
  by: impl-ATLAS-52
  at: 2026-12-10T02:25:34.524775Z
  progress: init in-repo done, tests green
  next: report
repository: atlas
reporter: rodrigomendes
source_key: maphome:init
created_at: 2026-12-10T00:52:32.154221Z
updated_at: 2026-12-11T21:43:27.169741Z
resolved_at: 2026-12-10T02:26:13.884268Z
---

## What to build

Running `atlas init` inside a single git repository (rather than a folder of clones) writes that Repository's own `.atlas/workspace.yaml`, listing its `origin`, so a mono-repo product goes from nothing to a scannable Workspace with one command.

## Acceptance criteria

- [ ] Inside a git repository with no `--root`, `atlas init` writes `<repo>/.atlas/workspace.yaml` with that Repository's `origin` under `repositories`.
- [ ] A Repository with no remote is refused with a clear message.
- [ ] The existing folder-of-clones behaviour (ATLAS-38) is unchanged; `--workspace` still overrides the destination.
- [ ] Running `atlas scan --workspace .atlas` straight after succeeds with no edits.

## Design (ADR-0006, docs/design.md §9–10)

A Workspace is usually one product, and each Workspace has one Map. A Map home is a git repository plus a folder:
- **Map repository**: a git repository holding only Maps, one folder per Workspace (today's model).
- **In-Repository Map**: a folder (`.atlas/` by default, configurable) at the root of any Repository of the Workspace, holding that one Workspace's files directly (`workspace.yaml`, `INDEX.md`, `units/`, `repositories/`, `domains/`, `map.json`). This is the default for mono-repo products (eztally, exatiq, lumiquo, koinkids). A multi-repo product (teramigo) may also use it, for example in its Knowledge repository.

If ADR-0006 is not on `main` yet, this section is the spec.