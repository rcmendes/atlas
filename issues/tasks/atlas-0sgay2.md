---
title: 'enrich run: show pending summary even when provider is missing; add run-path test'
status: done
key: ATLAS-71
resolution: completed
type: bug
priority: low
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-11T16:01:06.925834Z
updated_at: 2026-12-12T13:23:11.720510Z
resolved_at: 2026-12-12T13:23:11.720510Z
---

Follow-up to ATLAS-65 review (commit 317793b).
1. enrich.Run builds the provider before printing the pending summary, so with no provider configured the command errors without showing 'N of M Units pending'. Print the summary before newProvider (move summarize ahead of provider construction).
2. No test covers the stderr summary on 'atlas enrich run' (only 'pending' is tested).
Acceptance: run prints the summary on stderr even if the provider is unconfigured; test covers it.