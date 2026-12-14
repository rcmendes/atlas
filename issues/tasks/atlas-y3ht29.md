---
title: Extract per-Repository reading from scan.RunWithSummary
status: in_progress
key: ATLAS-92
type: task
priority: medium
parent: atlas-hn21vd
checkpoint:
  by: claude-92
  at: 2026-12-12T23:57:51.802288Z
  progress: reader extracted, scan tests added, go test ./... passes @1902332
  next: code-review
  blocker: Skill bedrock:implement cannot be invoked via the Skill tool (disable-model-invocation); needs the user to run /bedrock:implement
repository: atlas
assignee:
  name: claude-92
  kind: agent
lease:
  claimed_at: 2026-12-12T23:45:30.873812Z
  lease_until: 2026-12-13T00:25:07.012822Z
reporter: rodrigomendes
properties:
  orbit:
    ask:
      answer: User ran /bedrock:implement ATLAS-92 explicitly; proceed.
      answered_at: 2026-12-12T23:55:06.873392+00:00
      answered_by: claude-92
      assignee:
        kind: agent
        name: claude-92
      at: 2026-12-12T23:45:48.506392+00:00
      by: claude-92
      lease:
        claimed_at: 2026-12-12T23:45:30.873812Z
        lease_until: 2026-12-13T00:15:30.873812Z
      question: bedrock:implement is reserved for explicit user invocation and the Skill tool refused it. Please run /bedrock:implement for ATLAS-92 yourself, or confirm I may implement without the skill.
      return_to: in_progress
created_at: 2026-12-12T23:41:10.446273Z
updated_at: 2026-12-12T23:57:51.802288Z
---

## Problem
`internal/scan/scan.go` is the most-changed use case (about 15 functional commits: Map-only commits, excluded manifests, PR truncation, mapped-path SHA, zero-unit reasons) and has no tests of its own. It is covered only through the CLI suite (190 tests, about 77s; the slowest are setup tests that run a full scan). `RunWithSummary` is a 140-line function and `Deps` has 10 function fields; only the PR reader and the Extractor list are ever replaced in tests.

## Direction
- A Repository reading module returns, per Repository: view, descriptor, glossary, product areas, facts, commits, and the outcome (via PR / via commit / truncated, warnings).
- `scan` keeps Repository ordering, the "partial Map is never written" guard, merge, `requirementSource` and `History.Partial` (they need the merged Units), and the write.
- `Deps` shrinks to about 4 ports: workspace config, Repository reader, Extractors, Map store. Hexagonal rule kept: scan imports no adapter.
- Do not add seams where only one adapter exists. The PullRequestSource is the one real seam (GitHub plus a fake).
- Interface design is open: run design-it-twice before coding.

## Acceptance
- scan has its own tests that cross the new interface, without HOME, a Workspace list or a CLI.
- Existing CLI scan tests pass unchanged.
- Candidate approach is recorded in an ADR only if it changes a recorded decision (none does today).
