---
title: One default Workspace location shared by CLI and skill
status: done
key: ATLAS-40
resolution: completed
type: story
priority: medium
parent: atlas-6yd13e
checkpoint:
  by: impl-ATLAS-40
  at: 2026-12-10T00:55:45.229588Z
  progress: cycles 1-3 plus docs committed; install flag help and README/design/ADR layout documentation updated @4e174be
  next: edge review, merge integration branch, run go test ./... and go vet ./...
repository: atlas
reporter: rodrigomendes
source_key: setup-paths
created_at: 2026-12-09T22:32:57.204640Z
updated_at: 2026-12-11T21:43:25.642604Z
resolved_at: 2026-12-10T03:22:01.205759Z
---

The skill expects the Map at `~/.atlas/<ws>/<ws>/`; `atlas scan --workspace` accepts any path and the user chose two different ones before landing on the wrong one for the skill.

- Default `--workspace` to `~/.atlas/<name>/<name>`, where `<name>` comes from `--name` or the root's folder name.
- `atlas install` and the skill's Config derive the path from the same rule, with no `CHANGE-ME` placeholders left after install.
- If the Workspace is elsewhere, `atlas install` writes that path into the skill config, so skill and CLI cannot disagree.
- Document the layout in the README.


## Local-only Maps (no remote)

A Map does not need a git remote. ADR-0002 chose a shared repository for team sharing and nightly CI, but a solo user can scan locally (this is how teramigo was first set up).

- The `atlas` skill and `/atlas-enrich` accept a local Workspace path in their Config. When the Config has no Map URL, they skip the clone/`git pull` step and read the local folder.
- `atlas install` without `--map` writes that local path and leaves no `CHANGE-ME` placeholder.
- A stale-Map check still runs: the skill reports the Map's last scan time and says when it is old, since a local Map has no CI refresh.
- The skill states in one line that the Map is local-only, so the agent can mention it in Unknowns.
- `/atlas-enrich` in local mode skips the commit and push step.
