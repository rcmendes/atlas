---
title: 'Map home: Maps inside a Workspace Repository (ADR-0006)'
status: done
key: ATLAS-50
resolution: completed
type: epic
priority: high
repository: atlas
reporter: rodrigomendes
source_key: maphome:epic
created_at: 2026-12-10T00:52:32.153985Z
updated_at: 2026-12-11T21:43:26.470932Z
resolved_at: 2026-12-10T13:35:42.442519Z
---

Let a product keep its Map inside one of its own Repositories, so a mono-repo product needs no separate Map repository, while a multi-repo product may use a Map repository or host the Map in one of its Repositories.

Acceptance: in a mono-repo, `atlas init`, `atlas scan`, the nightly CI template, the `atlas` skill and `/atlas-enrich` all work with the Map in `.atlas/` and no other repository; teramigo works with its Map either in a Map repository or in `teramigo-hub`.

## Design (ADR-0006, docs/design.md §9–10)

A Workspace is usually one product, and each Workspace has one Map. A Map home is a git repository plus a folder:
- **Map repository**: a git repository holding only Maps, one folder per Workspace (today's model).
- **In-Repository Map**: a folder (`.atlas/` by default, configurable) at the root of any Repository of the Workspace, holding that one Workspace's files directly (`workspace.yaml`, `INDEX.md`, `units/`, `repositories/`, `domains/`, `map.json`). This is the default for mono-repo products (eztally, exatiq, lumiquo, koinkids). A multi-repo product (teramigo) may also use it, for example in its Knowledge repository.

If ADR-0006 is not on `main` yet, this section is the spec.