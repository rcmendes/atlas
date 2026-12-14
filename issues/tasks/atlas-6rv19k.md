---
title: map init tests rewrite the real ~/.claude skill and command with temp remotes
status: done
key: ATLAS-63
resolution: completed
type: bug
priority: high
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-10T21:03:14.212209Z
updated_at: 2026-12-11T21:43:27.286550Z
resolved_at: 2026-12-11T00:53:20.572882Z
---

## Symptom

After a test run, the user's real \`~/.claude/skills/atlas/SKILL.md\` and \`~/.claude/commands/atlas-enrich.md\` name a Go test temp directory as the Map repository, e.g. \`/var/folders/.../TestMapInitGitHubCreatesRepositoryOnlyAfterYes<N>/001/remote.git\`. \`/atlas-enrich\` then fails to pull or push, since that directory is gone. The path changed between two reads in one session, so it is rewritten on each run. Found in the teramigo Workspace (TERAMIGO-710).

## Root cause

\`atlas map init\` with a remote updates the harness skill and command under \`os.UserHomeDir()\` (internal/cli/mapinit.go:137). In internal/cli/mapinit_test.go only \`TestMapInitRemoteOnExistingLocalMapPushesHistoryAndUpdatesSkill\` (line 157) does \`t.Setenv("HOME", ...)\`. \`TestMapInitRemoteWithYesPushesAndSetsOrigin\` and \`TestMapInitGitHubCreatesRepositoryOnlyAfterYes\` call \`map init --remote/--github\` with \`yes\` and run against the real HOME. The \`atlas-36\` notes show earlier real-home backups for the same reason.

## Fix

- Isolate HOME for every test that can reach \`UserHomeDir\`: set it in a shared test helper or \`TestMain\` (temp dir, also \`XDG_*\` if used), not per test.
- Add a guard: fail the suite if \`~/.claude\` mtime or contents change, or if HOME is not under a temp dir when tests start.
- Audit setup/install/doctor tests for the same gap.

## Acceptance

- Running \`go test ./...\` leaves the real \`~/.claude\` and \`~/.atlas\` untouched.
- A regression test or TestMain guard fails when a test resolves the real home.