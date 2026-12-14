---
title: Scan a mono-repo with its Map in .atlas/
status: done
key: ATLAS-51
resolution: completed
type: story
priority: medium
parent: atlas-p5bwxb
checkpoint:
  by: impl-ATLAS-51
  at: 2026-12-10T01:34:16.252393Z
  progress: 'final: integration/atlas-6yd13e merged (already up to date); go test ./... and go vet ./... pass @7cebc32'
  next: ready for integration review; do not merge or close from this subtask
repository: atlas
reporter: rodrigomendes
source_key: maphome:scan
created_at: 2026-12-10T00:52:32.154197Z
updated_at: 2026-12-11T21:43:27.055552Z
resolved_at: 2026-12-10T02:23:46.462479Z
---

## What to build

`atlas scan --workspace <repo>/.atlas` scans a Workspace whose Map folder sits inside one of its own Repositories, with no other setup.

## Acceptance criteria

- [ ] `--root` is optional when the Workspace folder sits inside a Repository listed in `workspace.yaml`; it defaults to that host Repository's parent folder. Multi-repo Workspaces still find their other Repositories under it.
- [ ] The host Repository must be listed in `workspace.yaml` and match its `origin`; a host with no remote fails with a clear, actionable error (Unit keys need the remote name).
- [ ] The Map folder is never extracted from (already true) and commits that touch only the Map folder never count as citing changes for Requirement history.
- [ ] Changes inside the Map folder never make a Unit profile stale, including for a Unit at the Repository root.
- [ ] Commits touching only the Map keep the recorded SHA unchanged (already true; keep it covered).
- [ ] Covered by a test on a single-Repository fixture with the Map in `.atlas/`.

## Design (ADR-0006, docs/design.md §9–10)

A Workspace is usually one product, and each Workspace has one Map. A Map home is a git repository plus a folder:
- **Map repository**: a git repository holding only Maps, one folder per Workspace (today's model).
- **In-Repository Map**: a folder (`.atlas/` by default, configurable) at the root of any Repository of the Workspace, holding that one Workspace's files directly (`workspace.yaml`, `INDEX.md`, `units/`, `repositories/`, `domains/`, `map.json`). This is the default for mono-repo products (eztally, exatiq, lumiquo, koinkids). A multi-repo product (teramigo) may also use it, for example in its Knowledge repository.

If ADR-0006 is not on `main` yet, this section is the spec.