---
title: Requirement links through requirements.url
status: done
key: ATLAS-102
resolution: completed
type: task
priority: medium
labels:
- edge:merge
- kind:agent
links:
- type: blocks
  target: atlas-6q18ag
- type: relates-to
  target: atlas-gb25er
parent: atlas-fhez64
verification: config tests and a scan with and without the template
repository: atlas
reporter: rodrigomendes
source_key: bedrock:entry-points-links:08-requirement-url-template
properties:
  touches:
    paths:
    - internal/config
    - internal/scan
    - internal/mapwriter
created_at: 2026-12-13T15:16:17.843766Z
updated_at: 2026-12-13T15:25:50.448761Z
resolved_at: 2026-12-13T15:25:50.448761Z
---

## What to build
Delivers US-11, US-12. `workspace.yaml` accepts `requirements.url`, an http(s) template with exactly one `{id}`, validated at load. Each Requirement in Requirement history carries a URL built from the escaped ID in `map.json` and in the Unit markdown. Without the key a Requirement stays a plain ID.

## Acceptance criteria
- [ ] `https://tracker.example/browse/{id}` gives `PAY-1` the URL `https://tracker.example/browse/PAY-1` in `map.json` and the Unit markdown
- [ ] No template leaves plain IDs
- [ ] A template that is not http(s), or has no `{id}` or more than one, fails config load with an error naming `requirements.url`
- [ ] The ID is URL-escaped
