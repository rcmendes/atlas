---
title: /atlas-enrich command accepts arguments (--all, --unit) instead of prose-only hints
status: done
key: ATLAS-66
resolution: completed
type: story
priority: medium
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-11T01:34:05.738926Z
updated_at: 2026-12-11T21:46:09.709522Z
resolved_at: 2026-12-11T01:49:41.579793Z
---

## Problem
The generated /atlas-enrich command mentions --all and --unit only inside step 2 prose; the agent has no clean way to receive them, so forcing a refresh means editing the prompt.

## Acceptance
- The command template uses $ARGUMENTS (claude) and the equivalents for codex/devin, forwarding --all / --unit <key> to `atlas enrich pending`.
- States when to use --all: after a glossary change or a profile-quality pass.
- Golden test of the rendered command for each harness.