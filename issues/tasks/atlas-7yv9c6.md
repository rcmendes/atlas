---
title: GraphQL Extractor for schema files
status: done
key: ATLAS-101
resolution: completed
type: task
priority: medium
labels:
- edge:merge
- kind:agent
links:
- type: blocks
  target: atlas-j7706t
parent: atlas-fhez64
verification: Extractor tests for line numbers, extend type, no-root files, malformed files
repository: atlas
reporter: rodrigomendes
source_key: bedrock:entry-points-links:07-graphql-extractor
properties:
  touches:
    paths:
    - internal/adapters/graphql
    - internal/scan
created_at: 2026-12-13T15:16:17.822018Z
updated_at: 2026-12-13T21:35:17.310241Z
resolved_at: 2026-12-13T21:35:17.310241Z
---

## What to build
Delivers US-03. A new Extractor behind the Extractor port reads GraphQL schema files and emits one GraphQL Interface per file with root types, and one Entry point per Query, Mutation and Subscription field (`Query.order`), including fields added with `extend type`. It reads identifiers only, never descriptions. Malformed files are skipped with a warning.

## Acceptance criteria
- [ ] A schema with 2 Query fields, 1 Mutation field and 1 `extend type Query` field gives 4 Entry points under a GraphQL Interface
- [ ] Subscription fields count
- [ ] Descriptions and comments never reach the Map
- [ ] A schema with no root fields defines no Interface
