---
title: Structured logs for scans
status: done
key: ATLAS-26
resolution: completed
type: sub-task
priority: medium
labels:
- enhancement
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-26
  at: 2026-12-09T19:32:37.250168Z
  progress: merged integration tip, conflicts resolved, all tests green @9cdca52
  next: report branch and sha
verification: scan, enrich and install emit log/slog structured events; existing stderr message content is preserved; output remains parseable by current consumers.
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-09T19:07:31.142836Z
updated_at: 2026-12-11T21:46:07.641942Z
resolved_at: 2026-12-09T19:33:06.139841Z
---

docs/design.md section 13 asks for structured logs; the code uses ad-hoc fmt.Fprintf to stderr/stdout. Add log/slog structured events for scan, enrich and install, keeping the current stderr messages' content.