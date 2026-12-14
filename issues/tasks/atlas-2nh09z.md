---
title: The atlas skill finds an in-Repository Map from the checkout
status: done
key: ATLAS-53
resolution: completed
type: story
priority: medium
links:
- type: blocks
  target: atlas-j4tb9q
- type: blocks
  target: atlas-mss0pc
parent: atlas-p5bwxb
checkpoint:
  by: impl-ATLAS-53
  at: 2026-12-10T03:26:37.618717Z
  progress: all green @a3470f4
repository: atlas
reporter: rodrigomendes
source_key: maphome:skill
created_at: 2026-12-10T00:52:32.154244Z
updated_at: 2026-12-11T21:43:26.589012Z
resolved_at: 2026-12-10T03:27:17.171891Z
---

## What to build

`atlas install` with no arguments installs one `atlas` skill and `/atlas-enrich` with no Workspace baked in. Before each Job the skill looks for `.atlas/workspace.yaml` at the current Repository's root and reads that folder from the working tree as is, with no pull. An agent inside a mono-repo can run Discovery with no per-product install.

## Acceptance criteria

- [ ] `atlas install` (no `--map`) installs a Workspace-agnostic skill; installing never overwrites another product's setup.
- [ ] The skill resolves `git rev-parse --show-toplevel`, reads `<top>/.atlas/` when it holds `workspace.yaml`, and never pulls or clones in that case.
- [ ] When no Map is found, the skill says so and stops; it never works from a missing Map silently.
- [ ] The Scope brief names the commit SHA the Map was built from.
- [ ] Builds on ATLAS-40's install/skill changes rather than reverting them; local-only Maps keep working.

## Design (ADR-0006, docs/design.md §9–10)

A Workspace is usually one product, and each Workspace has one Map. A Map home is a git repository plus a folder:
- **Map repository**: a git repository holding only Maps, one folder per Workspace (today's model).
- **In-Repository Map**: a folder (`.atlas/` by default, configurable) at the root of any Repository of the Workspace, holding that one Workspace's files directly (`workspace.yaml`, `INDEX.md`, `units/`, `repositories/`, `domains/`, `map.json`). This is the default for mono-repo products (eztally, exatiq, lumiquo, koinkids). A multi-repo product (teramigo) may also use it, for example in its Knowledge repository.

If ADR-0006 is not on `main` yet, this section is the spec.