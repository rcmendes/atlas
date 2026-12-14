---
title: Finish doctor coverage and install-time Map URL validation
status: done
key: ATLAS-60
resolution: completed
type: story
priority: medium
links:
- type: blocks
  target: atlas-aq100e
parent: atlas-6yd13e
checkpoint:
  by: impl-ATLAS-60
  at: 2026-12-10T16:28:56.516591Z
  progress: Implemented and committed at 24601c5 on ticket/atlas-007a5x. Install validates --map URLs with time-boxed git ls-remote before writing config. Doctor validates configured/registered Map URLs, checks remote Workspace folders using dedicated-root or registered --path layouts, checks repository clones when scan root is inferable, and warns explicitly when it is not. Docs updated. integration/atlas-6yd13e merge was already up to date; go test ./... and go vet ./... pass.
  next: Review and merge ticket/atlas-007a5x into integration/atlas-6yd13e
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-10T15:22:53.700686Z
updated_at: 2026-12-11T21:43:26.237456Z
resolved_at: 2026-12-10T16:31:12.440706Z
---

ATLAS-43 was merged with explicit remaining gaps in its closing comment. Finish those acceptance criteria:

- `atlas install --map` validates a remote Map URL with `git ls-remote` before writing it into skill config. Validation failure must be a clear warning or error according to the existing UX, and tests must fake the git/ls-remote seam rather than use the network.
- `atlas doctor` flags a Map URL that does not resolve.
- `atlas doctor` flags a remote Map home that lacks the configured Workspace folder.
- `atlas doctor` checks whether Repositories listed in `workspace.yaml` are cloned under the scan root when that root can be determined; when it cannot be determined, report that explicitly instead of silently passing.
- Preserve the existing pass/fail-with-fix format, time-boxed external commands, and non-zero exit when something blocks a Job.
