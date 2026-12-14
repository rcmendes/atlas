---
title: Report why a Repository could not be opened
status: done
key: ATLAS-29
resolution: completed
type: sub-task
priority: medium
labels:
- bug
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-29
  at: 2026-12-09T19:32:42.234495Z
  progress: merged integration tip, all tests green @5dfb57b
  next: orchestrator merges ticket/atlas-s6zx7f into integration/atlas-jfwcqp
verification: When a clone exists but cannot be opened (no default branch, nested/non-top-level repo), scan reports the actual cause instead of 'no clone found'; the missing-clone case still reports correctly.
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-09T19:07:31.581448Z
updated_at: 2026-12-11T21:46:08.006018Z
resolved_at: 2026-12-09T19:33:40.140415Z
---

scan reports every Open failure (no default branch, not a top-level repo) as 'no clone found under <root>'. Surface the real cause.