---
title: atlas setup exits 1 after writing Workspace and Map when no harness directory exists
status: done
key: ATLAS-61
resolution: completed
type: bug
priority: medium
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-10T19:16:52.622502Z
updated_at: 2026-12-11T21:46:09.357194Z
resolved_at: 2026-12-10T19:25:31.556337Z
---

Found reviewing ATLAS-36. On a machine without ~/.claude (or other supported harness), 'atlas setup <root> --yes' scans, writes workspace.yaml and initializes the Map, then prints 'no supported harness found' and exits 1. A fresh machine without Claude Code lands in a half-done state. Fix: exit 0 with a note on installing later (atlas install --harness ...), or create the harness dir when --harness is given. Acceptance: setup on a HOME with no harness dir does not fail after writing the Workspace and Map, and tells the user the next step.