---
title: Skill version stamp, doctor migration checks, install.sh refreshes skills
status: done
key: ATLAS-81
resolution: completed
type: story
priority: medium
labels:
- needs-triage
links:
- type: blocks
  target: atlas-wsy7xn
parent: atlas-ae0pay
repository: atlas
reporter: rodrigomendes
source_key: setup-ergonomics:version
created_at: 2026-12-11T18:54:51.511638Z
updated_at: 2026-12-12T03:02:16.044386Z
resolved_at: 2026-12-12T03:02:16.044386Z
---

Problem
-------
After upgrading the binary the installed skill files are those of the previous version; machines set up on v0.16 have a Workspace-specific skill and `~/.atlas/<n>/<n>` folders.

Acceptance
----------
• Installed skill files record the Atlas version that wrote them; doctor flags a mismatch with the fix `atlas install`.
• install.sh runs `atlas install` when an atlas skill is already installed.
• doctor detects a Workspace-specific skill or a `~/.atlas/<n>/<n>` folder and prints `atlas setup` as the migration.