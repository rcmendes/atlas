---
title: Use rcmendes/atlas as the release repository and Go module path
status: done
key: ATLAS-59
resolution: completed
type: story
priority: medium
links:
- type: blocks
  target: atlas-mev501
- type: blocks
  target: atlas-aq100e
- type: blocks
  target: atlas-007a5x
parent: atlas-6yd13e
checkpoint:
  by: impl-ATLAS-59
  at: 2026-12-10T16:39:55.925602Z
  progress: Committed repository rename as 32cccfb. go test ./..., go vet ./..., and focused release/install script tests pass; integration merge was already up to date.
  next: Awaiting integration review/merge; ticket intentionally left open and branch unpushed.
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-10T15:21:05.694394Z
updated_at: 2026-12-11T21:43:26.118292Z
resolved_at: 2026-12-10T16:42:45.054106Z
---

User decision: use the real GitHub repository `github.com/rcmendes/atlas`; `github.com/apoema/atlas` does not resolve.

- Change the Go module path and all imports from `github.com/apoema/atlas` to `github.com/rcmendes/atlas`.
- Change release, install-script, docs, badge/link, and Go install URLs to `rcmendes/atlas`.
- Keep module/package names otherwise unchanged.
- Verify `go test ./...`, `go vet ./...`, and release-script/install tests.
