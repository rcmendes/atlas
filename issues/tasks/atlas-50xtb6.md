---
title: Glossary changes mark Unit profiles stale
status: done
key: ATLAS-64
resolution: completed
type: story
priority: medium
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-11T01:34:05.467469Z
updated_at: 2026-12-11T21:46:09.470821Z
resolved_at: 2026-12-11T01:44:15.283488Z
---

## Problem
The glossary is fed to enrichment, but the staleness fingerprint (internal/core/profiles.go) covers only Component, Interface and dependency names. After a glossary edit `atlas enrich pending` returns nothing, so users must know to pass `--all`.

## Acceptance
- A hash of the glossary terms a Unit's profile used is stored with the profile; a changed hash marks it stale (reason `glossary changed`).
- Glossary edits unrelated to a Unit do not mark it stale if that is cheap to detect; otherwise all profiles go stale.
- Test: change a glossary term, rescan, `enrich pending` lists the Units.