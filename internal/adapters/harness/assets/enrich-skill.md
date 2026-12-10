---
name: atlas-enrich
description: Refresh missing or stale Atlas Unit profiles for the {{WORKSPACE}} Workspace (the /atlas-enrich command)
---

Refresh the Unit profiles of the {{WORKSPACE}} Workspace's Map (Agent mode).

1. Pull the Map as the `atlas` skill describes: clone or `git pull --ff-only` `{{MAP_URL}}` in `~/.atlas/{{WORKSPACE}}`. The Workspace folder is `~/.atlas/{{WORKSPACE}}/{{WORKSPACE}}`.
2. Run `atlas enrich pending --workspace ~/.atlas/{{WORKSPACE}}/{{WORKSPACE}}`. It prints JSON: Units whose Unit profile is missing or stale (with the Components, Interfaces and relationships Atlas extracted) and the Workspace glossary. Nothing pending means you are done. To rewrite Unit profiles that are neither missing nor stale (e.g. after the glossary changed), add `--all` for every Unit, or `--unit <unit-key>` (repeatable) for chosen ones; Descriptor-stated profiles are never listed.
3. For each pending Unit, write a Unit profile as JSON with `purpose`, `capabilities`, `concepts`, `owningTeam`, `stack` and `components` (a short section per Component key). Use the glossary's vocabulary for Concepts. Names only, never values: no credentials, tokens or connection strings. Do not guess the owning team; leave it blank when unknown.
4. Pipe it in: `atlas enrich apply <unit-key> --workspace ~/.atlas/{{WORKSPACE}}/{{WORKSPACE}} < profile.json`. If Atlas rejects it, fix the profile and retry.
5. Commit and push the changed Map files to the Map repository's default branch.
