---
title: Scan commits by itself in a dedicated Map repository; CI template follows
status: done
key: ATLAS-79
resolution: completed
type: story
priority: medium
labels:
- needs-triage
links:
- type: blocks
  target: atlas-rvtd16
parent: atlas-ae0pay
repository: atlas
reporter: rodrigomendes
source_key: setup-ergonomics:commit
created_at: 2026-12-11T18:54:51.464800Z
updated_at: 2026-12-12T03:02:15.808348Z
resolved_at: 2026-12-12T03:02:15.808348Z
---

Problem
-------
Refreshes are reviewable only if the user remembers `--commit`; the CI template loops over several Workspaces per Map home, which ADR-0010 drops.

Acceptance
----------
• In a dedicated Map repository `atlas scan` commits its output; `--commit` is removed. It never commits into an In-Repository Map's host Repository.
• templates/atlas-map.yml uses `-C`, sets the git identity before scanning, only pushes for a dedicated Map, and drops the multi-Workspace loop.
• templates/template_test.go updated.