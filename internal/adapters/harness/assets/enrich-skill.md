---
name: atlas-enrich
description: Refresh missing or stale Atlas Unit profiles for the {{.Workspace}} Workspace (the /atlas-enrich command)
---

Refresh the Unit profiles of the {{.Workspace}} Workspace's Map (Agent mode).

{{if .MapURL}}1. Pull the Map as the `atlas` skill describes: clone or `git pull --ff-only` `{{.MapURL}}` in `{{.WorkspaceDir}}`: the Workspace folder itself is the Map repository root.
{{else}}1. Use the local-only Map in place; do not clone or pull. Read the `.atlas-scan` file modification time with `stat` as the `atlas` skill describes, report the Map's last scan time, and say when it is more than 24 hours old. The Workspace folder is `{{.WorkspaceDir}}`.
{{end}}2. Run `atlas enrich pending --workspace {{.WorkspaceDirShell}}`, followed by any `--all` / `--unit <unit-key>` flags the user passed when invoking this skill. It prints JSON: Units whose Unit profile is missing or stale (with the Components, Interfaces and relationships Atlas extracted) and the Workspace glossary. Nothing pending means you are done. Use `--all` (every Unit) after a glossary change or a profile-quality pass, when profiles that are neither missing nor stale should be rewritten; use `--unit <unit-key>` (repeatable) for chosen ones. Descriptor-stated profiles are never listed.
3. For each pending Unit, write a Unit profile as JSON with `purpose`, `capabilities`, `concepts`, `owningTeam`, `stack` and `components` (a short section per Component key). Use the glossary's vocabulary for Concepts. Names only, never values: no credentials, tokens or connection strings. Do not guess the owning team; leave it blank when unknown.
4. Pipe it in: `atlas enrich apply <unit-key> --workspace {{.WorkspaceDirShell}} < profile.json`. If Atlas rejects it, fix the profile and retry.
{{if .MapURL}}5. Commit and push the changed Map files to the Map repository's default branch.
{{else}}5. Do not commit or push: this local-only Map is already updated in place.
{{end}}
