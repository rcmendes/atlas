---
title: 'Command set: join, publish, skill-only install; drop init and map init'
status: done
key: ATLAS-77
resolution: completed
type: story
priority: medium
labels:
- needs-triage
links:
- type: blocks
  target: atlas-wsy7xn
- type: blocks
  target: atlas-rvtd16
parent: atlas-ae0pay
repository: atlas
reporter: rodrigomendes
source_key: setup-ergonomics:commands
created_at: 2026-12-11T18:54:51.418630Z
updated_at: 2026-12-12T03:02:15.568910Z
resolved_at: 2026-12-12T03:02:15.568910Z
---

Problem
-------
`init` and `map init` collide in name and are already steps of setup; `install` has two forms with an overloaded `--map`.

Acceptance
----------
• `atlas join <url|dir>` registers a Map home; the Map folder is inferred (`.` when workspace.yaml is at the root, else `.atlas`); no `--path`.
• `atlas publish [<workspace>] (<url> | --github <owner>/<name>)` replaces `map init --remote/--github`, keeps the explicit-yes prompt, and updates the Workspace list entry.
• `atlas install [--harness …]` only writes skill and command files.
• `atlas enrich` means today's `enrich run`; `enrich pending|apply` stay but are hidden from the main help.
• `atlas init` and `atlas map init` are removed; skill assets and doctor fixes reference the new commands.