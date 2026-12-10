---
name: atlas-enrich
description: Refresh missing or stale Atlas Unit profiles for the Workspace of the current Repository (the /atlas-enrich command)
---

Refresh the Unit profiles of the current Repository's in-Repository Map (Agent mode).

1. Find the Map as the `atlas` skill describes: `top=$(git rev-parse --show-toplevel)`; a local `$top/.atlas/workspace.yaml` wins, and then `map="$map"` and `host="$top"`. Otherwise use the skill's Workspace list lookup (`~/.atlas/workspaces.yaml`): `<map>` is the Map folder it resolves, `map` is that folder and `host=$(git -C "$map" rev-parse --show-toplevel)` is the Repository holding it. If neither finds a Map, say that no Atlas Map was found for this Repository and stop. If `host` is not a git work tree, say so and stop: `/atlas-enrich` commits and pushes the Map.
2. Check before writing anything. Find the default branch with `git -C "$host" symbolic-ref --short refs/remotes/origin/HEAD` (strip `origin/`). If the current branch is not the default branch, or `git -C "$host" status --porcelain` prints anything, refuse: say which check failed (the branch you are on, or the uncommitted changes) and that `/atlas-enrich` only runs on a clean checkout of the default branch so its commits never collide with the nightly scan's, then stop. Run `git -C "$host" pull --ff-only` before continuing.
3. Run `atlas enrich pending --workspace "$map"`. It prints JSON: Units whose Unit profile is missing or stale (with the Components, Interfaces and relationships Atlas extracted) and the Workspace glossary. Nothing pending means you are done.
4. For each pending Unit, write a Unit profile as JSON with `purpose`, `capabilities`, `concepts`, `owningTeam`, `stack` and `components` (a short section per Component key). Use the glossary's vocabulary for Concepts. Names only, never values: no credentials, tokens or connection strings. Do not guess the owning team; leave it blank when unknown.
5. Pipe it in: `atlas enrich apply <unit-key> --workspace "$map" < profile.json`. If Atlas rejects it, fix the profile and retry.
6. Commit only the files inside `$map` (`git -C "$host" add -- "$map" && git -C "$host" commit -m "Enrich Atlas Unit profiles" -- "$map"`) and push to the default branch.
