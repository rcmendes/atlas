---
title: Units without Components get thin profiles; surface that in doctor/enrich
status: done
key: ATLAS-68
resolution: completed
type: story
priority: low
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-11T01:34:06.006431Z
updated_at: 2026-12-11T21:46:10.067236Z
resolved_at: 2026-12-11T01:49:41.808441Z
---

## Problem
In the teramigo Map only teramigo-api has Components (14); six Units have none, so their profiles have no per-Component sections and Component-level changes cannot be seen.

## Acceptance
- `atlas doctor` reports Units with zero Components and kind-specific hint (Tauri, Flutter, Rust crates).
- Decide whether extractors should emit Components for these kinds; record the decision in an ADR or follow-up Issue.