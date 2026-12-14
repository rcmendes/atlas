---
title: README quickstart in the order a new user needs
status: done
key: ATLAS-45
resolution: completed
type: story
priority: low
links:
- type: blocks
  target: atlas-qaww70
- type: blocks
  target: atlas-prq0yf
- type: blocks
  target: atlas-v7nyxm
- type: blocks
  target: atlas-mev501
- type: blocks
  target: atlas-aq100e
- type: blocks
  target: atlas-007a5x
- type: blocks
  target: atlas-mzc9e3
parent: atlas-6yd13e
checkpoint:
  by: impl-ATLAS-45
  at: 2026-12-10T17:26:28.832807Z
  progress: 'Final branch tip eb43d4f: implementation commit 78f830b plus merge of integration/atlas-6yd13e at 22b4931. README quickstart follows install, setup with both Map homes, install --map, /atlas-enrich, first Discovery/Scope brief, CI refresh and doctor troubleshooting. CI template handles canonical dedicated Map workspace.yaml at repository root; docs aligned; enrich --all/--unit usage from integration preserved. go test ./... and go vet ./... pass after merge.'
  next: Orchestrator review/merge, then run the authorized real teramigo validation after merge
repository: atlas
reporter: rodrigomendes
source_key: setup-quickstart
created_at: 2026-12-09T22:32:57.852591Z
updated_at: 2026-12-11T21:43:26.356621Z
resolved_at: 2026-12-10T17:45:53.781063Z
---

The README lists commands but not the sequence. Add a short quickstart, tested against teramigo: install, `atlas setup`, run `/atlas-enrich`, ask the agent for a Scope brief, refresh with CI. Link the CI template and the doctor command for troubleshooting.
