---
title: 'Setup asks one question: show the plan, then Proceed? [Y/n]'
status: done
key: ATLAS-78
resolution: completed
type: story
priority: medium
labels:
- needs-triage
links:
- type: blocks
  target: atlas-scrq91
parent: atlas-ae0pay
repository: atlas
reporter: rodrigomendes
source_key: setup-ergonomics:prompt
created_at: 2026-12-11T18:54:51.441347Z
updated_at: 2026-12-12T03:02:15.693278Z
resolved_at: 2026-12-12T03:02:15.693278Z
---

Problem
-------
Setup asks up to four questions (workspace.yaml, Requirement pattern, Map location, a free-text harness list).

Acceptance
----------
• Setup prints one plan: Repositories, internal orgs, detected Requirement pattern, harnesses found, Map location; then a single `Proceed? [Y/n]`; `--yes` skips it.
• Harnesses are the ones detected on disk; `--harness` limits them.
• `--map` and `--local` are removed: setup always makes a local Map and ends by printing the `atlas publish` command.