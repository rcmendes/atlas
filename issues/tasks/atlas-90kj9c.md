---
title: 'Dockerfile and Tauri: Service signal, shallow Deployment, Bundles'
status: done
key: ATLAS-7
resolution: completed
type: sub-task
priority: medium
links:
- type: blocks
  target: atlas-j7nhhz
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-7
  at: 2026-12-09T17:41:50.971056Z
  progress: implemented, tests green @4fca1508e55db1c0293d9c354be53343345b61e7
  next: merge integration
reporter: rodrigomendes
source_key: ATLAS-1:docker-tauri
created_at: 2026-12-09T17:17:03.135677Z
updated_at: 2026-12-11T21:46:04.902424Z
resolved_at: 2026-12-09T17:42:23.021624Z
---

## Parent

ATLAS-1 (Atlas v1 spec)

## What to build

A Dockerfile marks its Unit as a Service unit and records a shallow Deployment. A Tauri app's configured frontend links the desktop App unit to the web Unit it packages through a Bundles Relationship. Deployment stays shallow as ADR-0004 requires.

## Acceptance criteria

- [ ] A Dockerfile alongside a Unit makes it a Service unit unless a Descriptor says otherwise
- [ ] The Deployment fact records only the tool and the Unit it deploys
- [ ] A Tauri frontend pointing at another Unit's build output yields Bundles from the desktop Unit to that Unit
- [ ] Impact analysis data in `map.json` shows the desktop Unit as affected by the bundled Unit
- [ ] Covered by Extractor fixture tests and one CLI test
