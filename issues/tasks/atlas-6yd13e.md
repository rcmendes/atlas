---
title: 'Frictionless setup: from install to a working Map in one command'
status: done
key: ATLAS-36
resolution: completed
type: epic
priority: high
links:
- type: adr
  target:
    system: adr
    id: docs/adr/0006-map-home-can-be-inside-a-workspace-repository.md
    url: docs/adr/0006-map-home-can-be-inside-a-workspace-repository.md
- type: adr
  target:
    system: adr
    id: docs/adr/0007-install-script-over-homebrew-tap.md
    url: docs/adr/0007-install-script-over-homebrew-tap.md
repository: atlas
reporter: rodrigomendes
source_key: setup-epic
properties:
  delivery-atlas:
    branch: integration/atlas-6yd13e
    pr_url: https://github.com/rcmendes/atlas/pull/10
    repo: atlas
created_at: 2026-12-09T22:32:56.668711Z
updated_at: 2026-12-11T21:43:24.804085Z
resolved_at: 2026-12-10T19:08:47.936563Z
---

Setting Atlas up on teramigo (2026-12-09) took about a dozen manual steps and hit six dead ends. The goal: a new user goes from "no atlas" to "agent can run Discovery on my Workspace" with one command and no hand-edited files.

Frictions seen, in order:
1. Atlas is only built from a checkout (`go install ./cmd/atlas`); the code sat on an unmerged-looking branch; no release binary.
2. `~/go/bin` not on PATH, so `atlas: command not found` with no hint.
3. `atlas scan` fails with "workspace.yaml not found" and no next step; the file's schema is only discoverable by reading `internal/config/config.go`.
4. The user guessed a Workspace path (`~/.atlas/teramigo/teramigo`, then `<root>/atlas`); the skill hard-codes `~/.atlas/<ws>/<ws>` and a `CHANGE-ME` Map URL, so the scan output and the skill disagree.
5. No way to create or publish the Map repository; `atlas install` needs `--map <url>` that does not exist yet.
6. The skill and `/atlas-enrich` are installed separately from the scan, and the user cannot tell what is installed.
7. After the first scan the output gives no per-repository result or next step (teramigo-hub yielded no Unit with no explanation).

Acceptance: stories below done, and a fresh machine reaches a first Discovery with `atlas setup` plus at most one confirmation.
