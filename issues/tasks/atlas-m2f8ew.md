---
title: API-mode Enrichment needs only ANTHROPIC_API_KEY
status: done
key: ATLAS-80
resolution: completed
type: story
priority: medium
labels:
- needs-triage
parent: atlas-ae0pay
repository: atlas
reporter: rodrigomendes
source_key: setup-ergonomics:enrich
created_at: 2026-12-11T18:54:51.486796Z
updated_at: 2026-12-12T03:02:15.926782Z
resolved_at: 2026-12-12T03:02:15.926782Z
---

Problem
-------
`enrich run` needs an uncommented `enrichment:` block with provider, model and api_key_env.

Acceptance
----------
• With no `enrichment:` block and `ANTHROPIC_API_KEY` set, `atlas enrich` uses Anthropic and a current Sonnet model.
• The block remains for overrides (model, api_key_env); doctor checks the effective key.
• Setup's last line prints `atlas enrich` when the key is set, `/atlas-enrich` otherwise; setup never enriches on its own.