---
title: Dedicated Map repository uses the Workspace folder as its git root
status: done
key: ATLAS-58
resolution: completed
type: story
priority: high
parent: atlas-6yd13e
checkpoint:
  by: impl-ATLAS-58
  at: 2026-12-10T15:44:14.647025Z
  progress: 'Implemented: skill and /atlas-enrich clone/pull the Workspace folder itself; install --map registration defaults path to ''.''; docs aligned. Merged integration/atlas-6yd13e cleanly; go test ./... and go vet ./... pass.'
  next: Review and merge ticket/atlas-aq100e into integration/atlas-6yd13e
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-10T15:21:05.545377Z
updated_at: 2026-12-11T21:43:25.406031Z
resolved_at: 2026-12-10T15:50:03.186928Z
---

User decision: for a dedicated Map repository, the Workspace folder itself is the canonical git repository root. Do not change in-Repository Maps (`.atlas/` inside a product Repository).

Currently `atlas setup` and `atlas map init` initialize/publish the Workspace folder, but the installed remote skill treats its parent as the Map checkout. For the default `~/.atlas/<name>/<name>` this means the skill pulls or clones `~/.atlas/<name>` while the actual repository is `~/.atlas/<name>/<name>`, so a remote setup cannot refresh.

- Make the Workspace-specific skill and `/atlas-enrich` clone/pull the Workspace folder itself when a dedicated Map has a remote.
- Keep local-only behavior unchanged: no clone/pull and no commit/push by the skill.
- Align `atlas install --map` registration defaults/docs with the Workspace-folder-as-root model where applicable; preserve `--path` for repository homes that genuinely contain multiple Workspace folders.
- Update README/design/ADR text that describes the dedicated Map layout.
- Test the exact default `~/.atlas/<name>/<name>` install shape and a custom Workspace path; no network in tests.
