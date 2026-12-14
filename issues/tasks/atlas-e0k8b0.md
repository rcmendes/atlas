---
title: Descriptor, precedence and conflicts
status: done
key: ATLAS-10
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-629a3q
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-10
  at: 2026-12-09T17:37:10.395898Z
  progress: all criteria green, integration merged
  next: report
reporter: rodrigomendes
source_key: ATLAS-1:descriptor
created_at: 2026-12-09T17:17:03.217856Z
updated_at: 2026-12-11T21:46:05.314502Z
resolved_at: 2026-12-09T17:37:24.035725Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

A Repository's `.atlas.yaml` (or Backstage `catalog-info.yaml`) states or corrects Units, Components, Domains, owners and whether it is a Knowledge repository. Facts merge with precedence Descriptor, then Extracted, then Inferred, and disagreements between Extractors are flagged in the Map.

## Acceptance criteria

- [ ] A Descriptor can add, rename (Display name), re-kind or remove a Unit or Component
- [ ] Owners come from the Descriptor, then CODEOWNERS, else stay blank
- [ ] A Repository can be declared a Knowledge repository
- [ ] Precedence Descriptor > Extracted > Inferred holds for every fact kind
- [ ] Conflicting facts from two Extractors appear as flagged conflicts in `map.json` and the Unit page
- [ ] Covered by Descriptor-reader tests and CLI tests
