---
title: Distribute atlas as a release binary with a PATH check
status: done
key: ATLAS-42
resolution: completed
type: story
priority: medium
parent: atlas-6yd13e
checkpoint:
  by: impl-ATLAS-42
  at: 2026-12-10T00:17:41.012917Z
  progress: 'done: 4 cycles, 13 new tests, full go test+vet pass after merging integration/atlas-6yd13e @28aa386'
  next: review and merge into integration; ATLAS-43 extends doctor with more checks
repository: atlas
reporter: rodrigomendes
source_key: setup-install-dist
created_at: 2026-12-09T22:32:57.466631Z
updated_at: 2026-12-11T21:43:25.760442Z
resolved_at: 2026-12-10T00:19:43.078631Z
---

Install today is `go install ./cmd/atlas` from a checkout, then fixing `~/go/bin` on PATH by hand.

- Publish release binaries (darwin/linux, arm64/amd64) from tagged builds; the CI template already says to pin `ATLAS_VERSION`, so this is also needed there.
- One-line install script and a Homebrew tap, or one of them, to be decided.
- `atlas version` prints version and commit.
- If `atlas` runs but its directory is not on PATH in a login shell, `atlas doctor` (below) says how to fix it.
