---
name: atlas-enrich
description: Refresh missing or stale Atlas Unit profiles for the Workspace of the current Repository (the /atlas-enrich command)
---

Refresh the Unit profiles of the current Repository's in-Repository Map (Agent mode).

1. Find the Map as the `atlas` skill describes: `top=$(git rev-parse --show-toplevel)`, then the Workspace folder is `$top/.atlas`. If `$top/.atlas/workspace.yaml` does not exist, say that no Atlas Map was found for this Repository and stop. Do not clone or pull.
2. Check before writing anything. Find the default branch with `git -C "$top" symbolic-ref --short refs/remotes/origin/HEAD` (strip `origin/`). If the current branch is not the default branch, or `git -C "$top" status --porcelain` prints anything, refuse: say which check failed (the branch you are on, or the uncommitted changes) and that `/atlas-enrich` only runs on a clean checkout of the default branch so its commits never collide with the nightly scan's, then stop. Run `git -C "$top" pull --ff-only` before continuing.
3. Run `atlas enrich pending --workspace "$top/.atlas"`. It prints JSON: Units whose Unit profile is missing or stale (with the Components, Interfaces and relationships Atlas extracted) and the Workspace glossary. Nothing pending means you are done.
4. For each pending Unit, write a Unit profile as JSON with `purpose`, `capabilities`, `concepts`, `owningTeam`, `stack` and `components` (a short section per Component key). Use the glossary's vocabulary for Concepts. Names only, never values: no credentials, tokens or connection strings. Do not guess the owning team; leave it blank when unknown.
5. Pipe it in: `atlas enrich apply <unit-key> --workspace "$top/.atlas" < profile.json`. If Atlas rejects it, fix the profile and retry.
6. Commit only the files inside `$top/.atlas` (`git -C "$top" add .atlas && git -C "$top" commit -m "Enrich Atlas Unit profiles" -- .atlas`) and push to the default branch.
