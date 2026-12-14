---
title: 'Tauri: Descriptor-declared Components; doctor stops warning for Flutter and Rust crates'
status: done
key: ATLAS-70
resolution: completed
type: story
priority: medium
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-11T02:16:37.350066Z
updated_at: 2026-12-11T21:46:09.829091Z
resolved_at: 2026-12-11T16:04:02.870629Z
---

## Problem
In the teramigo Map only teramigo-api has Components (14 of 7 Units' worth); the Tauri, Flutter and Rust crate Units have none, so profiles have no per-Component sections, Discovery cannot name the part of a Unit to change, and Component-level staleness cannot register. ADR 0008 (ATLAS-68) recorded the decision not to emit Components for these kinds; revisit it.

## Acceptance
- Decide per kind what a Component is (for example Rust workspace members or crate modules, Flutter feature folders or packages, Tauri commands) from manifests and folder structure only, with Extracted provenance.
- Update or supersede ADR 0008 with the decision.
- Extractors emit the Components; `atlas doctor` no longer warns for those Units.
- Tests per extractor with a fixture repository.