---
title: 'atlas init: generate workspace.yaml from a folder of clones'
status: done
key: ATLAS-38
resolution: completed
type: story
priority: high
parent: atlas-6yd13e
checkpoint:
  by: impl-ATLAS-38
  at: 2026-12-10T00:57:11.780399Z
  progress: 'complete: init generation, inference, overwrite diff, docs; go test ./... and go vet ./... green @9e7409a'
  next: integration review/merge by orchestrator
repository: atlas
reporter: rodrigomendes
source_key: setup-init
created_at: 2026-12-09T22:32:56.952097Z
updated_at: 2026-12-11T21:43:25.047812Z
resolved_at: 2026-12-10T01:17:52.735079Z
---

`atlas scan` needs `workspace.yaml` and the user had to write it by hand from the source.

- `atlas init --root <dir> [--workspace <dir>]` walks `--root` one level, takes each git repo's `origin` URL, and writes `workspace.yaml` with `repositories`.
- Infers `internal.git_orgs` when most remotes share an organisation (apoema-ai on teramigo) and says so.
- Detects a likely Knowledge repository (PRD, glossary, ADR folders) and proposes it under `knowledge`; never guesses silently.
- Skips folders that are not git repos or have no remote, and lists them.
- Refuses to overwrite an existing file unless `--force`; otherwise prints the diff.
- Leaves optional blocks (`requirements.pattern`, `enrichment`) as commented examples.
