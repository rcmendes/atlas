---
title: 'Blank owning team: validator and /atlas-enrich disagree'
status: done
key: ATLAS-20
resolution: completed
type: sub-task
priority: medium
labels:
- bug
parent: atlas-jfwcqp
checkpoint:
  by: impl-ATLAS-20
  at: 2026-12-09T19:29:50.267775Z
  progress: 1 tdd cycle done, go test ./... green @cba9128
  next: merge integration tip, report branch
verification: Applying an /atlas-enrich result with blank owningTeam succeeds (or the command/skill text consistently requires a team); profile, command and skill text state the same rule; re-running enrich on teramigo applies without invented team names.
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-09T18:56:41.577322Z
updated_at: 2026-12-11T21:46:06.915359Z
resolved_at: 2026-12-09T19:30:15.073346Z
---

Found running ATLAS-19 on teramigo. The /atlas-enrich command tells the agent to leave owningTeam blank when unknown, but UnitProfileFrom rejects a blank owningTeam, so the first apply of all 9 profiles failed and the agent invented a team name from the GitHub org. Decide one rule (accept blank, or make the command say so) and make profile, command and skill text agree.