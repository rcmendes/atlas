---
title: Select a Workspace by name or from the current folder; -C replaces --workspace
status: done
key: ATLAS-76
resolution: completed
type: story
priority: high
labels:
- needs-triage
links:
- type: blocks
  target: atlas-wsy7xn
parent: atlas-ae0pay
repository: atlas
reporter: rodrigomendes
source_key: setup-ergonomics:select
created_at: 2026-12-11T18:54:51.397999Z
updated_at: 2026-12-12T03:02:15.452987Z
resolved_at: 2026-12-12T03:02:15.452987Z
---

Problem
-------
Follow-up commands default `--workspace` to the current folder and `scan` needs `--root` every time, so `atlas enrich pending` outside the Map folder says "no Map found: run atlas scan first" and `atlas scan --name x` fails (ADR-0010).

Acceptance
----------
• scan, enrich, view, repos and benchmark take an optional positional Workspace name.
• Without a name: the current folder is searched on disk first (`workspace.yaml` in it, or `.atlas/workspace.yaml` at its git top-level), then through the Workspace list (current Repository's origin).
• A git-style global `-C <dir>` replaces every `--workspace <dir>` flag.
• `atlas scan` uses the recorded scan root; `--root` stays as an override.
• `atlas setup` with no arguments re-runs the Workspace the current folder belongs to, else uses the current folder as root.
• Errors when nothing matches name the Workspaces in the list.