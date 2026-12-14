---
title: 'Non-source files: view-level vendored skip, skipped path groups, docs-drift hint'
status: ready
key: ATLAS-83
type: epic
priority: medium
links:
- type: adr
  target:
    system: file
    id: atlas/docs/adr/0011-atlas-reads-no-prose-and-hints-at-docs-drift.md
- type: adr
  target:
    system: file
    id: atlas/docs/adr/0012-map-records-skipped-path-groups.md
repository: atlas
reporter: rodrigomendes
source_key: bedrock:non-source-files:spec
created_at: 2026-12-12T23:20:17.721967Z
updated_at: 2026-12-12T23:21:46.659655Z
---

## Problem Statement

Atlas reads a fixed set of non-source files as signals (OpenAPI specs, Dockerfiles, CODEOWNERS, Descriptors, conventions) and never prose documents. Three gaps follow from how that works today. Dependency and build-output folders (`node_modules`, `vendor`, `target`) are skipped by each Extractor on its own, so OpenAPI specs and convention matches inside them still become facts. A Unit or file hidden by a skip rule leaves no trace in the Map, so a missing Unit cannot be diagnosed. A rewritten README can make a Unit profile wrong with no signal, because staleness only follows Extracted facts.

## Solution

Dependency and build-output folders are skipped once, by the Repository view, for every Extractor. Each scan records the skipped path groups per Repository with the rule that hid them. Each scan also records a hash of each Repository's README and AGENTS.md, and `atlas enrich pending` offers "docs changed" as a separate optional hint that never makes a Unit profile stale. Atlas still never reads prose content.

## User Stories

### US-01 Ignore vendored OpenAPI specs
**As a** **maintainer**, **I want** an OpenAPI spec under `vendor/`, `node_modules/` or `target/` to produce no *Interface*, **so that** a third-party spec is not mapped as my own.

### US-02 Ignore vendored convention matches
**As a** **maintainer**, **I want** a file under a dependency folder never to match a *Convention rule*, **so that** vendored files do not become facts.

### US-03 New Extractors inherit the skip
**As an** **Extractor author**, **I want** the dependency-folder skip applied by the Repository view, **so that** my *Extractor* cannot forget it.

### US-04 See skipped path groups
**As a** **maintainer**, **I want** the *Map* to list the *Skipped path groups* of each *Repository*, **so that** I can tell why a *Software unit* is missing.

### US-05 See the rule behind a group
**As a** **maintainer**, **I want** each *Skipped path group* to name the rule that hid it, such as dependency folder, spikes, examples, fixtures or `exclude`, **so that** I know which setting to change.

### US-06 Keep the record small and stable
**As a** **maintainer**, **I want** *Skipped path groups* recorded as folders or `exclude` entries and not as files, **so that** the committed *Map* does not churn on every scan.
Scanning an unchanged *Repository* twice writes identical Map files.

### US-07 Record Root docs hashes
**As a** **maintainer**, **I want** each scan to record a hash of the *Root docs* of each *Repository*, **so that** a later change to them can be detected without storing their content.

### US-08 Hint at docs drift
**As an** **agent**, **I want** `atlas enrich pending` to report *Docs drift* for a *Unit profile* written before the *Root docs* changed, **so that** I can decide whether to re-read the docs.

### US-09 Keep docs drift apart from staleness
**As a** **maintainer**, **I want** *Docs drift* never to make a *Unit profile* stale, **so that** doc edits do not trigger mass re-enrichment.

### US-10 Stay deterministic on prose
**As a** **maintainer**, **I want** Atlas to keep reading no prose content from README, AGENTS.md or ADRs, **so that** scans stay deterministic and *Enrichment* input stays *Extracted facts* and glossary terms.

### US-11 Keep the Descriptor whole
**As a** **maintainer**, **I want** the *Descriptor* to be read from the unfiltered *Repository* view, **so that** a *Descriptor* inside a skipped folder is still honoured as today.

## Implementation Decisions

- The shared skip rule (`ports.Skipped`) gains the dependency-folder check; per-Extractor calls to the old helper are removed. The Descriptor keeps reading the unfiltered view.
- The skip function reports which rule matched, so the scan can group skipped paths by folder or `exclude` entry with that rule name.
- The Repository record in the Map gains skipped path groups and the README and AGENTS.md hashes, next to the existing Root docs paths. Hashes are blob hashes; content is never stored.
- `atlas enrich pending` adds a docs-drift reason beside the stale reason. A Unit profile compares the hashes of its Repository at write time with the current ones. The stored Unit profile gains an optional docs hash recorded at write time, as the glossary hash already is; a profile without it gets no hint. Unlike the glossary hash, a docs change sets no stale reason.
- No change to staleness rules (ADR 0003), no prose reading (ADR 0011), no `include` override for first-party code under `vendor/` (deferred).
- Single repo (atlas); all changes are in this repo.

## Testing Decisions

- A good test drives `atlas scan` through `cli.Run` on a fixture Repository and asserts on the written Map files and on `enrich pending` output. It never asserts on internals.
- One seam: the `atlas scan` and `atlas enrich pending` commands via `cli.Run`. It catches wrong facts, missing records and wrong hints; it misses which Extractor caused a fault, which the per-adapter tests and `ports/filter_test.go` cover.
- Prior art: `internal/cli/exclude_test.go`, and `TestScanWritesMapWithStampedExtractedFacts` and `TestScanIsDeterministic` in `internal/cli/cli_test.go`.

## Threat Model

- Assets: the committed Map; the Unit profiles; the Repository contents.
- Actors: a Repository contributor who can add files, and anyone who can read the Map.
- Abuse: a hostile vendored or dependency folder plants a spec or convention match to inject fake Interfaces. Mitigation: dependency folders are skipped for every Extractor.
- Abuse: skipped path groups or hashes leak sensitive data through the committed Map. Mitigation: only folder and `exclude` names and blob hashes are recorded, never file content, and Unit paths already appear in the Map.
- Abuse: a prose doc carries instructions aimed at the enrichment agent. Mitigation: Atlas never reads or forwards prose content (ADR 0011).

## Non-functional Requirements

- Performance: one extra pass over the file list and one hash per README and AGENTS.md per Repository; no measurable scan slowdown.
- Determinism and idempotency: scanning an unchanged Repository twice writes byte-identical Map files.
- Observability: skipped path groups are the new diagnostic; no new logs.
- Data retention and privacy: no file content is stored; only names and hashes.
- Migration and rollback: Maps and Unit profiles written before this change have no hashes. Missing hashes mean no docs-drift hint, never an error. Rolling back leaves extra fields that older readers must ignore.
- Compatibility: existing Map fields keep their names and meaning.

## Acceptance Criteria

- [ ] A scan of a Repository holding an OpenAPI spec under `vendor/`, `node_modules/` and `target/` produces no Interface from them.
- [ ] A file under a dependency folder matching a Convention rule produces no fact.
- [ ] A Descriptor under a skipped folder is still read.
- [ ] The Map lists, per Repository, each skipped path group with its rule, as folders or `exclude` entries and never as files.
- [ ] Two scans of an unchanged Repository write identical Map files.
- [ ] The Map records hashes for README and AGENTS.md and never their content.
- [ ] After a README edit, `atlas enrich pending` reports docs drift for that Repository's Unit profiles and the profiles are not marked stale.
- [ ] A Unit profile written before this change produces no docs-drift hint and no error.
- [ ] No Extractor still calls the old per-Extractor dependency-folder helper.
- [ ] `go test ./...` passes.

## Out of Scope

- Reading prose content of README, AGENTS.md or ADRs.
- An `include` override for first-party code under `vendor/`.
- Per-file skipped records.
- Honouring `.gitignore`.

## Further Notes

Decisions are recorded in ADR 0011 and ADR 0012. A sub-agent's first report wrongly said only the docker and entrypoints Extractors skip dependency folders; in fact gomod, npm, cargo, pub, httpuse, docker and entrypoints do. OpenAPI and the convention rules do not. The Descriptor adapter was checked: it reads only `.atlas.yaml` and `catalog-info.yaml`, from the unfiltered view. Existing code makes a Unit profile stale with reason "glossary changed" when the glossary hash differs, which ADR 0003 and the *Stale unit profile* entry do not mention; docs drift deliberately does not follow that.
