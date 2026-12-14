---
title: Create and publish the Map repository
status: done
key: ATLAS-41
resolution: completed
type: story
priority: high
parent: atlas-6yd13e
checkpoint:
  by: impl-ATLAS-41
  at: 2026-12-10T00:19:04.516290Z
  progress: 'done: map init (local/remote/github+yes-gate), scan --commit, skill rewire; merged integration/atlas-6yd13e; go test+vet green @48cf183'
  next: review and merge into integration/atlas-6yd13e; ATLAS-40 should make the skill read a local Map path without pulling
repository: atlas
reporter: rodrigomendes
source_key: setup-map-repo
created_at: 2026-12-09T22:32:57.337071Z
updated_at: 2026-12-11T21:43:25.169534Z
resolved_at: 2026-12-10T00:21:48.909050Z
---

`atlas install --map <url>` assumes a Map repository exists; nothing creates one.

- `atlas map init [--remote <url> | --github <owner>/<name>] [--local]`: `git init` the Workspace folder, commit, and optionally create the GitHub repo (via `gh`, only with confirmation) and push.
- `--local` supports a Map with no remote; the skill then reads the local folder and skips `git pull`. State the trade-off (no sharing, no CI refresh).
- `atlas scan` can commit its output on request (`--commit`) so refreshes are one step.
- Never publishes without an explicit yes: the Map names Repositories and Units and may be private.


## Acceptance: local-only is a first-class option

- `--local` is a supported end state, not a fallback: `atlas setup` and `atlas map init` finish successfully with no remote and say what is lost (sharing, CI refresh, other machines).
- A local Map may still be a git repository with commits and no remote, so changes stay reviewable; `atlas scan --commit` works there.
- Adding a remote later is one command (`atlas map init --remote <url>`) that pushes the existing history and updates the skill Config.
- Pairs with ATLAS-40: the skill and `/atlas-enrich` must run against a local Workspace path without pulling.
