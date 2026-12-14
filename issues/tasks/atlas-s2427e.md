---
title: Re-running setup keeps hand edits in workspace.yaml
status: done
key: ATLAS-73
resolution: completed
type: story
priority: high
parent: atlas-ae0pay
checkpoint:
  by: claude
  at: 2026-12-11T19:14:17.189020Z
  progress: 'PR open: https://github.com/rcmendes/atlas/pull/17 (ticket/atlas-s2427e, 85edff2); go test ./... passes.'
  next: Review and merge PR 17, then orbit done.
repository: atlas
reporter: rodrigomendes
source_key: setup-ergonomics:merge
created_at: 2026-12-11T18:54:51.323739Z
updated_at: 2026-12-11T21:43:27.893598Z
resolved_at: 2026-12-11T19:32:59.895660Z
---

Problem
-------
Re-running `atlas setup` forces `atlas init`, which re-renders workspace.yaml from discovery and silently drops `exclude`, `conventions`, `knowledge`, `enrichment` and hand-written `requirements` (reproduced: an added `exclude: [vendor]` is removed by `atlas setup <root> --yes`). ADR-0010 makes re-running setup the migration path, so this must hold first.

Acceptance
----------
• A re-run changes only `repositories`: new clones are added; a listed Repository with no clone on this machine is kept and flagged "no clone found" in the output, never removed.
• `internal`, `knowledge` and `requirements` are proposed only when the key is absent.
• Every other key and every comment survives byte-for-byte (edit through the YAML node tree, not a re-render).
• CLI test on a fixture Workspace: hand edits survive a re-run; a new clone is added; a missing clone is flagged and kept.