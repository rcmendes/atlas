# A Map can live in a folder inside one of its Workspace's Repositories

ADR-0002 put every Map in a dedicated Map repository. Most products are mono-repos: one Repository is the whole Workspace, so a dedicated repository per product doubles what has to be created, cloned and kept in step for no gain. A Map therefore has a Map home, which is a git repository plus a folder: either a Map repository (one folder per Workspace) or an in-Repository Map (`.atlas/` by default) in any Repository of the Workspace, so a multi-repo product can also keep its Map in one of its own Repositories, such as its Knowledge repository. Everything else in ADR-0002 still holds: the Map is plain files committed to git, built once by scheduled CI, and read by every harness.

## Considered Options

- **Dedicated Map repository only** (ADR-0002): one extra repository per product, which is too much for a mono-repo.
- **A separate branch in the product Repository** (such as `atlas/map`): keeps the Map out of the default branch's history, but agents could no longer read it from the checkout they already have, and forges and CI handle orphan branches poorly.
- **In-Repository only**: forces multi-repo products to pick a host Repository even when they would rather keep the Map apart.

## Consequences

- The scan excludes the Map folder from extraction. Changes to it never make a Unit profile stale and never count as citing changes for Requirement history. Scans commit it straight to the default branch with `[skip ci]`.
- The host Repository stays listed in `workspace.yaml` and must have a remote, because Unit keys are built from remote names.
- The `atlas` skill no longer has one Workspace baked in. Before each Job it looks for `.atlas/workspace.yaml` at the current Repository's root, which it reads from the working tree as is. Failing that, it looks the current Repository's `origin` up in `~/.atlas/workspaces.yaml`, a local list that `atlas install --map <url> [--path <folder>]` writes, and pulls a clone of that Map home into `~/.atlas/<workspace>/`. It asks when several Workspaces match and stops when none does. One machine can therefore serve many products.
- `/atlas-enrich` writes to an in-Repository Map only from a clean checkout of the default branch, so its commits never collide with the nightly scan's.
