---
title: Reconcile glossary-triggered staleness with ADR 0003
status: ready
key: ATLAS-84
type: task
priority: medium
repository: atlas
reporter: rodrigomendes
source_key: bedrock:non-source-files:glossary-stale
created_at: 2026-12-12T23:22:50.494578Z
updated_at: 2026-12-12T23:22:50.494578Z
---

## What to build

Existing code marks a Unit profile stale with reason "glossary changed" whenever the Workspace glossary hash differs from the one stored with the profile (`internal/core/profiles.go`). ADR 0003 and the **Stale unit profile** glossary entry say a profile goes stale only when the Unit's Extracted facts change. The code comment already calls the behaviour a noisy shortcut.

Decide which is right, then make them agree:

- Keep the code: amend ADR 0003 (or add a superseding ADR) and the **Stale unit profile** entry to say a glossary change also stales profiles, and consider narrowing it to the terms a profile uses.
- Keep the docs: remove the glossary-triggered stale reason.

Found while writing ATLAS-83; docs drift there deliberately does not follow this pattern.

- [ ] The decision is recorded in an ADR or an ADR amendment.
- [ ] `GLOSSARY.md` and the code describe the same staleness rule.
- [ ] `go test ./...` passes.
