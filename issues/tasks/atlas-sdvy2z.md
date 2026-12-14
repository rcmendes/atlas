---
title: Ignore spike and example folders when finding Units
status: done
key: ATLAS-21
resolution: completed
type: sub-task
priority: medium
labels:
- enhancement
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-21
  at: 2026-12-09T19:32:56.884744Z
  progress: implemented + committed @7bc3197, all tests green
  next: merge integration tip, submit evidence
verification: atlas scan on the teramigo Workspace no longer emits Units for paths under spikes/, examples/, fixtures/ (or configured excludes); a workspace.yaml exclude list is honored; the Tauri frontend wrapper package.json is not emitted as its own Library Unit (it is recorded as a Bundle of the web export per design.md section 5).
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-09T18:56:41.738268Z
updated_at: 2026-12-11T21:46:07.040494Z
resolved_at: 2026-12-09T19:33:54.461924Z
---

Found running ATLAS-19 on teramigo. teramigo-hub/spikes/neon-auth-exit became a Unit, and desktop (a Tauri frontend wrapper package) is read as a separate Library. Add a way to exclude paths (workspace.yaml) and a default skip for spikes, examples, fixtures; reconsider Tauri-wrapper package.json as its own Unit.