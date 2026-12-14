---
title: 'Scan summary: per-Repository result and next steps'
status: done
key: ATLAS-44
resolution: completed
type: story
priority: medium
parent: atlas-6yd13e
checkpoint:
  by: impl-ATLAS-44
  at: 2026-12-10T00:46:48.889737Z
  progress: 'final: scan summary implemented; integration/atlas-6yd13e merged; go test ./... and go vet ./... pass @dac7fce'
  next: review ticket/atlas-tbn9z8 and merge into integration/atlas-6yd13e
repository: atlas
reporter: rodrigomendes
source_key: setup-first-scan
created_at: 2026-12-09T22:32:57.724853Z
updated_at: 2026-12-11T21:43:26.002271Z
resolved_at: 2026-12-10T00:51:25.954489Z
---

The first scan printed only `scan started` / `scan completed repositories=6 units=7`. The teramigo-hub Repository produced no Unit and nothing said why; Domains and Capabilities were blank with no pointer to enrichment.

- Print a table at the end: Repository, Units found, Components, warnings; mark Repositories with zero Units and the reason (no recognised manifest, excluded path, not cloned).
- Print the next step: `/atlas-enrich` or `atlas enrich run`, and how many Units lack a Unit profile.
- Keep the structured logs for scripts; the table goes to stderr only when attached to a terminal.
