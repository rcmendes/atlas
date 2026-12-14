---
title: 'atlas install: choose which harnesses to write'
status: done
key: ATLAS-23
resolution: completed
type: sub-task
priority: medium
labels:
- enhancement
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-23
  at: 2026-12-09T19:30:20.452541Z
  progress: implemented --harness flag and Codex ~/.agents/skills path; all tests green @da9d5b8
  next: merge integration tip, report branch+sha
verification: atlas install --harness <name> writes only that harness's files; the Codex target path is verified against a real Codex install; default behaviour unchanged.
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-09T18:56:42.042630Z
updated_at: 2026-12-11T21:46:07.292629Z
resolved_at: 2026-12-09T19:30:48.079764Z
---

Found running ATLAS-19. atlas install writes into every harness folder found under the home folder, with no flag to pick one. Add --harness (claude|codex|devin), and verify the Codex skills path, which was a guess.