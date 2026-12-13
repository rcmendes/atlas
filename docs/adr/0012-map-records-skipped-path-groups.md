# The Map records skipped path groups per Repository, not skipped files

Atlas hides some paths from every Extractor: `spikes`, `examples` and `fixtures` folders, dependency and build-output folders (`node_modules`, `vendor`, `target`), and the Workspace's `exclude` entries. Today a hidden Unit leaves no trace, and only a Repository with zero Units gets a reason. Each scan now records, per Repository, the skipped path groups with the rule that hid them, for example `vendor/ (dependency folder)` or `legacy/* (exclude)`. A group is the matched folder or the `exclude` entry, not the individual files.

Dependency and build-output folders are skipped by the Repository view for every Extractor, not by each Extractor on its own, so a new Extractor cannot forget the rule.

## Considered Options

- **Record every skipped file**: complete, but bloats the Map and churns on every scan. Rejected.
- **Keep the silence**: a missing Unit cannot be diagnosed from the Map. Rejected.

## Consequences

The record is deterministic and small, so it diffs cleanly in the committed Map files (ADR 0002). A Repository that keeps first-party code under `vendor/` loses it until an `include` override exists, which is deferred.
