---
title: Cut env-var noise in Unresolved uses
status: done
key: ATLAS-22
resolution: completed
type: sub-task
priority: medium
labels:
- enhancement
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-22
  at: 2026-12-09T19:32:04.221670Z
  progress: env-var classification done, tests green @722df96
  next: merge integration tip and report
verification: On the teramigo Workspace, DATABASE_URL-style infrastructure variables no longer appear as Unresolved uses while genuine service-to-service env-var uses still do; benchmark/scan output reflects the split.
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-09T18:56:41.894696Z
updated_at: 2026-12-11T21:46:07.168467Z
resolved_at: 2026-12-09T19:32:35.345420Z
---

Found running ATLAS-19 on teramigo. The httpuse scan lists generic env vars (DATABASE_URL, OTEL_EXPORTER_OTLP_TRACES_ENDPOINT, AUTH_JWKS_URL) as Unresolved uses on the API. Separate infrastructure/data-store variables from service-to-service uses so Unresolved uses stay actionable.