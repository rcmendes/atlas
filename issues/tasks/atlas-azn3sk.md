---
title: '`atlas install` with the atlas skill and Playbooks'
status: done
key: ATLAS-16
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-c4173z
parent: atlas-jfwcqp
reporter: rodrigomendes
source_key: ATLAS-1:install-skill
created_at: 2026-12-09T17:17:03.374219Z
updated_at: 2026-12-11T21:46:06.216056Z
resolved_at: 2026-12-09T18:08:04.159048Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

`atlas install` writes the `atlas` skill and the `/atlas-enrich` command into each harness's global skills folder it finds, configured with the Map repository URL. The skill pulls the Map into `~/.atlas/<workspace>/` before each Job and carries the three Playbooks.

## Acceptance criteria

- [ ] Detects installed harnesses and writes the skill into each one's global skills folder; nothing is written into product Repositories
- [ ] The Discovery Playbook goes from a work description through the Map index and Unit profiles to Units, Components and Repositories
- [ ] The Impact analysis Playbook lists direct users, indirect users up to two hops, and Pins, and treats Client libraries as see-through
- [ ] The Scope definition Playbook produces a five-section Scope brief including Unknowns
- [ ] `/atlas-enrich` drives `atlas enrich pending` and `apply`
- [ ] Covered by a CLI test against a fake home folder
