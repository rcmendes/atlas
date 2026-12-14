---
title: 'CI template: robust Repository list and a built binary'
status: done
key: ATLAS-28
resolution: completed
type: sub-task
priority: medium
labels:
- bug
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-28
  at: 2026-12-09T19:31:03.982406Z
  progress: atlas repos subcommand + pinned ATLAS_VERSION install; go vet and go test ./... green @94e1ae9
  next: merge integration tip and report
verification: The CI template enumerates Repositories by parsing workspace.yaml through an atlas subcommand (handles non-github hosts and URLs without .git); the atlas binary install uses a pinned version/release instead of @latest.
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-09T19:07:31.431744Z
updated_at: 2026-12-11T21:46:07.881917Z
resolved_at: 2026-12-09T19:31:30.847022Z
---

templates/atlas-map.yml finds Repositories with sed/grep for github.com or .git (other hosts and URLs without .git are skipped) and installs with go install @latest. Parse workspace.yaml properly (atlas subcommand to list repositories) and install a pinned release/build.