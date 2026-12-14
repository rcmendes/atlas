---
title: 'Map inside a scanned Repository: every scan records a new SHA'
status: done
key: ATLAS-48
resolution: completed
type: bug
priority: medium
repository: atlas
reporter: rodrigomendes
source_key: map-in-scanned-repo-sha-churn
created_at: 2026-12-09T23:59:41.217121Z
updated_at: 2026-12-11T21:46:09.120937Z
resolved_at: 2026-12-10T00:09:24.320591Z
---

Seen on teramigo (2026-12-09). The Map lives in `teramigo-hub/atlas/`, and `teramigo-hub` is also one of the Workspace's Repositories (its Knowledge repository). `workspace.yaml` excludes `atlas`, so Extractors never read the Map, but `internal/scan/scan.go:62` still records `view.SHA()` for the Repository. Each Map commit moves the hub's SHA, so the next scan rewrites "Last scanned SHA" in `repositories/apoema-ai__teramigo-hub.md` and `map.json` even when nothing else changed. A rescan right after merging the Map produced exactly that two-line diff. Nightly CI would commit it every run and never settle.

This also breaks the design's promise that unchanged facts produce no diff.

Acceptance:
- If every change in a Repository since its last scanned SHA is under `exclude:` paths (or the Map's own folder), the scan keeps the previous SHA and writes no diff.
- Or, decided alternative: record the SHA of the last commit that touched non-excluded paths (`git log -1 -- . ':!atlas'`) instead of HEAD.
- Test: fixture Workspace where the Map folder lives in a scanned Repository; scan, commit only under the Map folder, scan again: no file changes.
- Relates to ATLAS-41 (Map location): document that a Map inside a scanned Repository is supported.
