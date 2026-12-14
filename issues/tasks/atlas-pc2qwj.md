---
title: 'enrich pending/run: explain an empty result and the --all escape hatch'
status: done
key: ATLAS-65
resolution: completed
type: story
priority: medium
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-11T01:34:05.601156Z
updated_at: 2026-12-11T21:46:09.587981Z
resolved_at: 2026-12-11T01:43:43.399436Z
---

## Problem
`atlas enrich pending` prints `units: []` and exits. A user running it against teramigo (all 7 profiles current) cannot tell nothing is wrong, nor how to force a rewrite.

## Acceptance
- On stderr, `pending` and `run` print a one-line summary: N of M Units pending (missing/stale/requested counts), and when 0, 'all profiles current; --all or --unit <key> rewrites them'.
- JSON output on stdout unchanged.
- Test covers the 0-pending message.