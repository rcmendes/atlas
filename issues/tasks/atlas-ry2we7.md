---
title: 'Benchmark: hide neighbouring Requirements and keep the case list out of the agent''s view'
status: done
key: ATLAS-24
resolution: completed
type: sub-task
priority: medium
labels:
- bug
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-24
  at: 2026-12-09T19:36:39.340049Z
  progress: 'merged integration tip (resolved ghpr conflict: kept run() wrapper + title field); go test ./... green; final sha 5113355'
  next: orchestrator merges ticket/atlas-ry2we7 into integration/atlas-jfwcqp
verification: A benchmark run with sibling-prefix hiding produces scores not inflated by leaked Requirements; the agent-facing run exposes no case list; gh pull request history availability for teramigo-hub is explained in the ticket.
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-09T18:56:42.222499Z
updated_at: 2026-12-11T21:46:07.408709Z
resolved_at: 2026-12-09T19:36:57.255904Z
---

Found running ATLAS-19. benchmark hide removes only the target Requirement's history, so sibling Requirements (PAY-9, PAY-11..14) leak the answer; scores are an upper bound (sample of 10: repository recall 1.00 precision 0.80, component recall 0.82 precision 0.84). Add an option to hide a whole ID prefix or area, and a way to run the sample without exposing cases output. Also investigate why gh pull request history was unavailable for teramigo-hub.