---
title: The Workspace list is the only way the skill finds a Map
status: done
key: ATLAS-75
resolution: completed
type: story
priority: high
links:
- type: blocks
  target: atlas-s2427e
parent: atlas-ae0pay
checkpoint:
  by: claude
  at: 2026-12-11T22:30:58.238106Z
  progress: 'PR open: https://github.com/rcmendes/atlas/pull/18 (ticket/atlas-wsy7xn, 5857510); go test ./... passes (26 packages); v0.16 sandbox migration verified.'
  next: 'Review and merge PR 18, then orbit done. ADR-0010 needs amendments: root lookup outside a work tree, file://localhost folder remotes, install --map registers until ATLAS-77.'
repository: atlas
reporter: rodrigomendes
source_key: setup-ergonomics:list
created_at: 2026-12-11T18:54:51.373990Z
updated_at: 2026-12-12T00:38:26.975985Z
resolved_at: 2026-12-11T22:42:19.475571Z
---

Problem
-------
A harness holds one `atlas` skill; the Workspace-specific skill makes a second `atlas setup` replace the first Workspace's skill and blocks the Workspace-agnostic skill an In-Repository Map needs (ADR-0010).

Acceptance
----------
• `atlas setup` records every layout (dedicated local, dedicated published, In-Repository) in the Workspace list, with the scan root for this machine.
• A dedicated Map lives at `~/.atlas/<name>` (no more `~/.atlas/<name>/<name>`).
• setup refuses a name already listed for a different Map home and suggests `--name`; re-running for the same home updates the entry.
• Only the registry-driven skill and /atlas-enrich assets remain; the Workspace-specific assets, `harness.Rewire` and the "kept" logic are removed.
• CLI test: setup of two Workspaces leaves both reachable through the one skill.