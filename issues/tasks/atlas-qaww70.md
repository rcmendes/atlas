---
title: 'atlas setup: one guided command from install to first Map'
status: done
key: ATLAS-37
resolution: completed
type: story
priority: high
links:
- type: blocks
  target: atlas-s783hd
- type: blocks
  target: atlas-zrk1a2
- type: blocks
  target: atlas-mss0pc
- type: blocks
  target: atlas-tbn9z8
- type: blocks
  target: atlas-mfxrpg
- type: blocks
  target: atlas-2nh09z
parent: atlas-6yd13e
checkpoint:
  by: rodrigomendes
  at: 2026-12-10T14:08:07.753833Z
  progress: atlas setup implemented and reviewed on ticket/atlas-qaww70 (c35a8dd + fixes); tests green
  next: Merge into integration/atlas-6yd13e; mono-repo default needs ATLAS-52/53 merged first
repository: atlas
reporter: rodrigomendes
source_key: setup-command
created_at: 2026-12-09T22:32:56.825933Z
updated_at: 2026-12-11T21:43:24.922853Z
resolved_at: 2026-12-10T14:24:39.294317Z
---

One command that chains the manual steps: discover repos, write `workspace.yaml`, scan, create the Map repository, install the skill, and print what to run next (`/atlas-enrich`).

Behaviour:
- `atlas setup <root> [--name <workspace>] [--map <url>|--local] [--harness ...] [--yes]`.
- Interactive by default: shows each decision (repos found, internal orgs, Map location, harnesses) with a default, accepts Enter; `--yes` takes every default, for scripts.
- Idempotent: re-running updates `workspace.yaml` and the Map instead of failing or duplicating.
- Ends with a summary: Units found per Repository, what was installed where, the next command.
- Composed from the stories under this epic; each piece also works alone.

Acceptance: on the teramigo folder (six sibling repos), `atlas setup ~/workspace/apoema/products/teramigo` leaves a scanned Map and an installed skill with no hand-edited file.
