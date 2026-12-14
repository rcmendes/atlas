---
title: Missing workspace.yaml error should say how to fix it
status: done
key: ATLAS-39
resolution: completed
type: story
priority: medium
parent: atlas-6yd13e
checkpoint:
  by: impl-ATLAS-39
  at: 2026-12-10T00:10:00.699624Z
  progress: 'done: 1 cycle, 2 tests, integration merged (already up to date), go build/vet/test all green @1859581'
  next: review and merge into integration/atlas-6yd13e
repository: atlas
reporter: rodrigomendes
source_key: setup-scan-hint
created_at: 2026-12-09T22:32:57.078750Z
updated_at: 2026-12-11T21:43:25.525766Z
resolved_at: 2026-12-10T00:15:37.469453Z
---

Today: `workspace.yaml not found in <dir>` and nothing else (seen twice on teramigo).

- Message names the file, the folder searched, and the fix: "run `atlas init --root <dir>` or create it; see README Workspace section".
- When `--workspace` does not exist at all, say that instead of "workspace.yaml not found", and suggest checking the path.
- Same hint wherever `config.Load` is called (scan, repos, enrich).
