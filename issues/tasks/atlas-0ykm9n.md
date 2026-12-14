---
title: 'Walking skeleton: scan one Cargo crate into a Map'
status: done
key: ATLAS-2
resolution: completed
type: sub-task
priority: medium
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-2
  at: 2026-12-09T17:29:40.913980Z
  progress: Go skeleton done, tests green @08e68dd19139e4e4feff7a672c8435404ffc61c6
  next: none
reporter: rodrigomendes
source_key: ATLAS-1:skeleton
created_at: 2026-12-09T17:17:03.011757Z
updated_at: 2026-12-11T21:46:04.260544Z
resolved_at: 2026-12-09T17:29:52.561291Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

`atlas scan --root <dir>` reads a Workspace's `workspace.yaml`, finds a single Cargo crate in one Repository and writes a Map for it. This ticket sets up the Go module project, the Repository reader, the Extractor port (with its Structure stage), a minimal merge core and the Map writer, plus both test seams the spec defines: Extractor tests on file-tree fixtures and CLI tests on fixture Workspaces built as temporary git repositories.

## Acceptance criteria

- [ ] `workspace.yaml` lists Repositories by remote URL and is validated on load; invalid config fails with a clear message
- [ ] `atlas scan --root <dir>` resolves each Repository to a folder named after it and reports any it cannot find instead of skipping silently
- [ ] A single-crate Repository yields one Unit keyed by remote name plus path, with a Display name from the crate name
- [ ] `map.json`, `INDEX.md` and `units/<unit>.md` are written into the Workspace folder
- [ ] Every fact is tagged Extracted and stamped with its Repository and default-branch commit SHA
- [ ] The Cargo Extractor is tested through the Extractor port on a file-tree fixture, and the scan is tested through the CLI on a temporary git repository
- [ ] Identifiers (Unit key) are distinct Go types with a validating `From`/`Of` constructor
