---
title: atlas install derives the Workspace name from the Map folder, not the Workspace
status: done
key: ATLAS-67
resolution: completed
type: bug
priority: high
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-11T01:34:05.869719Z
updated_at: 2026-12-11T21:43:27.406575Z
resolved_at: 2026-12-11T01:49:41.693120Z
---

## Problem
`atlas install --map <url> --workspace ~/.atlas/teramigo/teramigo-hub/atlas` writes 'the atlas Workspace' into the skill and command because the name is the last path segment (the in-repo Map folder is called atlas). Teramigo's skill therefore says atlas.

## Acceptance
- Name comes from workspace.yaml (or an explicit --name), falling back to the folder only when neither exists; for a Map inside a Workspace Repository (ADR-0006) it uses the Repository's Workspace name.
- Skill and command text for the teramigo Map say teramigo.
- Test with a Map living in an atlas/ subfolder.