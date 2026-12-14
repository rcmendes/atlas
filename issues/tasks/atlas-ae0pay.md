---
title: 'Simpler install and configuration: one skill, the Workspace list, fewer commands'
status: done
key: ATLAS-72
resolution: completed
type: epic
priority: high
labels:
- needs-triage
repository: atlas
reporter: rodrigomendes
source_key: setup-ergonomics:epic
created_at: 2026-12-11T18:54:51.302106Z
updated_at: 2026-12-12T13:23:17.971135Z
resolved_at: 2026-12-12T13:23:17.971135Z
---

Design agreed in the grilling session of 2026-12-11. Decisions: ADR-0010 (docs/adr/0010-one-skill-finds-every-workspace-through-the-workspace-list.md); vocabulary: GLOSSARY.md (Workspace, Map folder, Workspace list, Harness).

Target journey:
  curl … | sh            # install or upgrade (refreshes skills)
  atlas setup            # one plan, one Proceed? [Y/n]
  atlas scan|enrich|view # inside any clone of the product, no arguments
  atlas publish --github me/x-map
  atlas join <url>       # another machine
  atlas doctor           # incl. migration from the v0.16 layout

Breaking changes are allowed (v0.x), no aliases; migration is re-running `atlas setup`, which doctor prints.