---
title: Detect the Requirement ID pattern from git history
status: done
key: ATLAS-69
resolution: completed
type: story
priority: high
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-11T02:16:37.211201Z
updated_at: 2026-12-11T21:43:27.538343Z
resolved_at: 2026-12-11T02:34:50.851595Z
---

## Problem
Requirement history (and so `atlas benchmark`) needs `requirements.pattern` in workspace.yaml. Atlas does not detect it. On the teramigo Workspace the Map has no history and `atlas benchmark cases` fails with 'no Requirement history', although PR titles and commit subjects carry IDs in mixed shapes (`teramigo-13f2ag`, `teramigo-19lz`, `#227`).

## Acceptance
- `atlas setup` and/or `atlas doctor` sample the default-branch commit subjects and merged PR titles of the Workspace's Repositories, find recurring ID-shaped tokens (prefix plus suffix, case-insensitive), and propose a pattern with its match count and a few examples.
- The proposal is written to workspace.yaml only after the user confirms; never silently.
- Mixed shapes in one Workspace produce a single pattern that covers the dominant ones, or a list if the config allows it; say which commits would stay unmatched.
- doctor warns when no pattern is set and the history shows IDs.
- Tests: fixture history with two ID shapes; a Workspace with no IDs proposes nothing.