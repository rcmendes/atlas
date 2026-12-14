---
title: gRPC Extractor for proto files
status: done
key: ATLAS-100
resolution: completed
type: task
priority: medium
labels:
- edge:merge
- kind:agent
links:
- type: blocks
  target: atlas-j7706t
- type: relates-to
  target: atlas-7yv9c6
parent: atlas-fhez64
verification: Extractor tests for line numbers, multi-service files, no-service files, malformed files
repository: atlas
reporter: rodrigomendes
source_key: bedrock:entry-points-links:06-grpc-extractor
properties:
  touches:
    paths:
    - internal/adapters/grpc
    - internal/scan
created_at: 2026-12-13T15:16:17.800775Z
updated_at: 2026-12-13T15:31:59.221Z
resolved_at: 2026-12-13T15:31:59.221Z
---

## What to build
Delivers US-02. A new Extractor behind the Extractor port reads `.proto` files and emits one gRPC Interface per file with services, and one Entry point per method named `<package>.<Service>/<Method>`, with file and line. It reads identifiers only, never comments or descriptions (ADR 0011). Malformed files are skipped with a warning.

## Acceptance criteria
- [ ] A `.proto` with 2 services and 3 methods gives 3 Entry points under gRPC Interfaces
- [ ] A `.proto` with only messages gives no Interface
- [ ] Several services in one file and the package prefix are handled
- [ ] Comments never reach the Map
- [ ] Entry points get links through the permalink ticket
