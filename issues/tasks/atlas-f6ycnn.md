---
title: Unreadable map.json must not make scan drop every Unit profile
status: done
key: ATLAS-91
resolution: completed
type: bug
priority: high
parent: atlas-hn21vd
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-12T23:41:10.297268Z
updated_at: 2026-12-12T23:45:30.690987Z
resolved_at: 2026-12-12T23:45:30.690987Z
---

## Problem
`mapwriter.ReadPrevious` treated an existing but unparseable `map.json` as "no previous Map". `core.CarryProfiles` then had nothing to carry and `scan` overwrote the Map with every Unit profile gone, exiting 0.

## Fix (done in the working tree, not yet committed)
- `mapwriter.ReadPrevious` returns `([]core.MapUnit, error)`: missing file is `nil, nil`; unreadable file is an error naming `map.json`.
- `scan.Deps.ReadPrevious` takes the same signature and `RunWithSummary` returns the error before anything is written.
- Test: `TestScanWithAnUnreadableMapKeepsItInsteadOfDroppingEveryProfile` (internal/cli/scancommit_test.go) failed before the fix and passes after; `go test ./...` is green.

## Left to do
- Commit and merge.
- Follow-up, optional: `mapwriter.Read` still reports a corrupt file as "no Map" to `enrich`, `benchmark` and `doctor`. That is safe (they write nothing from it) but the message is misleading.

## Acceptance
- Scan over a corrupt map.json exits non-zero, names the file, and leaves it untouched.
- Scan with no map.json still works.
