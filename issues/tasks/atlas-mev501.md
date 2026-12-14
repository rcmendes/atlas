---
title: 'atlas setup: offer an in-Repository Map for a mono-repo'
status: done
key: ATLAS-57
resolution: completed
type: story
priority: high
parent: atlas-6yd13e
checkpoint:
  by: impl-ATLAS-57
  at: 2026-12-10T15:43:44.089261Z
  progress: 'implemented in-Repository Map setup for mono-repo roots: detection, mono-repo init flow, scan-root inference, Workspace-agnostic install; docs updated; tests+vet green; integration/atlas-6yd13e merged'
  next: review and merge ticket/atlas-mev501 into integration
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-10T15:21:05.379916Z
updated_at: 2026-12-11T21:43:25.285239Z
resolved_at: 2026-12-10T15:50:03.081965Z
---

`atlas setup` currently always writes the Map to the dedicated default Workspace folder (`~/.atlas/<name>/<name>`), even when the setup root is itself one git Repository. ATLAS-37 was closed with this gap explicitly noted.

For a mono-repo product root, setup must offer the in-Repository Map home as the default:

- Detect when `<root>` is itself a git work tree rather than a folder of sibling clones.
- Default to `<root>/.atlas` and run the ATLAS-52 mono-repo `atlas init` flow there.
- Scan it using the ATLAS-51 root inference (`atlas scan --workspace <root>/.atlas` without a separate `--root`).
- Install the ATLAS-53 Workspace-agnostic skill so agents find `.atlas/` from the checkout.
- Preserve the existing dedicated-Map flow for a folder of sibling clones.
- Interactive mode asks before writing; `--yes` takes the default; re-running is idempotent.
- Document the behavior and test it on a single-repository fixture, including repeat runs.
