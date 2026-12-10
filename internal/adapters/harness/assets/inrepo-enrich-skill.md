---
name: atlas-enrich
description: Refresh missing or stale Atlas Unit profiles for the Workspace of the current Repository (the /atlas-enrich command)
---

Refresh the Unit profiles of the current Repository's in-Repository Map (Agent mode).

1. Find the Map as the `atlas` skill describes: `top=$(git rev-parse --show-toplevel)`, then the Workspace folder is `$top/.atlas`. If `$top/.atlas/workspace.yaml` does not exist, say that no Atlas Map was found for this Repository and stop. Do not clone or pull.
2. Run `atlas enrich pending --workspace "$top/.atlas"`. It prints JSON: Units whose Unit profile is missing or stale (with the Components, Interfaces and relationships Atlas extracted) and the Workspace glossary. Nothing pending means you are done.
3. For each pending Unit, write a Unit profile as JSON with `purpose`, `capabilities`, `concepts`, `owningTeam`, `stack` and `components` (a short section per Component key). Use the glossary's vocabulary for Concepts. Names only, never values: no credentials, tokens or connection strings. Do not guess the owning team; leave it blank when unknown.
4. Pipe it in: `atlas enrich apply <unit-key> --workspace "$top/.atlas" < profile.json`. If Atlas rejects it, fix the profile and retry.
5. Leave the changed Map files in the working tree for the user to commit with the rest of the change.
