---
title: Deepen the scan, Map and git modules (architecture review 2026-12-12)
status: ready
key: ATLAS-90
type: epic
priority: medium
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-12T23:41:10.147365Z
updated_at: 2026-12-12T23:41:10.147365Z
---

Outcome of the 2026-12-12 architecture review, validated against the code. Only proposals that held up are filed; the others are recorded here so they are not re-suggested.

## Filed
- Unreadable map.json must not drop Unit profiles (defect; fix is in the working tree, uncommitted).
- Extract Repository reading out of scan.RunWithSummary.
- Consolidate git execution and folder/origin identity helpers.

## Not filed, with the reason
- Workspace list module: already one cohesive type in cli/installmap.go; doctor's second parse is ~10 lines; the matching rules also live in skill.md prose, which a package move does not fix. Revisit only if the list grows again.
- Map module (load / find Unit / save) and mapwriter rename: only 5 callers and the churn is in rendering. The one real problem there is the read defect above.
- Thin cli (setup / doctor use cases): depends on the above and the 190 CLI tests are real coverage.

## Done when
Both child issues are done and the defect issue is merged.
