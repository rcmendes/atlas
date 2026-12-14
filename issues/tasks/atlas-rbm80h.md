---
title: 'Requirement history: read commits alongside pull requests'
status: done
key: ATLAS-27
resolution: completed
type: sub-task
priority: medium
labels:
- bug
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-27
  at: 2026-12-09T19:31:41.176740Z
  progress: union PR+commit requirement history, PR titles read, mixed source @89a7c10; go test ./... green
  next: merge integration tip and report
verification: Requirement history includes IDs from commit messages and PR titles as well as bodies; the reported history source reflects a mixed PR+commit source; teramigo demo history no longer silently drops commit-only citations.
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-09T19:07:31.280464Z
updated_at: 2026-12-11T21:46:07.763600Z
resolved_at: 2026-12-09T19:32:13.509618Z
---

Story 54. When gh works, only PR bodies are read; IDs cited only in direct-to-default commits are lost and the history source claims complete. Union PR and commit sources, read PR titles too, and mark history source mixed accurately.