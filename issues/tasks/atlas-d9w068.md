---
title: 'Convention rules: pinned contracts'
status: done
key: ATLAS-9
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-2e6xz8
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-9
  at: 2026-12-09T17:42:10.891368Z
  progress: implemented, merged integration, tests green
reporter: rodrigomendes
source_key: ATLAS-1:convention-rules
created_at: 2026-12-09T17:17:03.187133Z
updated_at: 2026-12-11T21:46:05.179256Z
resolved_at: 2026-12-09T17:43:08.734789Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

House conventions are declared in `workspace.yaml` as Convention rules (file pattern plus field mapping) and turned into facts without a new Extractor; the first use is a pinned-contract file naming a provider Repository, release tag and contract asset.

## Acceptance criteria

- [ ] A Convention rule maps a matching file's fields to a used Interface with a Pin, tagged Extracted
- [ ] The used Interface links to the provider's OpenAPI Interface when the provider is in the Workspace
- [ ] Invalid rules fail config validation with a clear message
- [ ] Covered by an Extractor fixture test and a CLI test
