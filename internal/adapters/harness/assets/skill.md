---
name: atlas
description: Use before planning or scoping work across several Repositories of the {{.Workspace}} Workspace. Reads the Atlas Map to find which Units, Components and Repositories a piece of work touches (Discovery), who uses an Interface or Library unit (Impact analysis), and writes a Scope brief (Scope definition).
---

# Atlas

Atlas keeps a Map of the {{.Workspace}} Workspace: Software units, their Components, Interfaces and Relationships, Unit profiles and Requirement history.

## Config

{{if .MapURL}}- Map repository: `{{.MapURL}}`
- Map checkout: `{{.CheckoutDir}}`
{{else}}- Map repository: none (local-only)
{{end}}- Workspace: `{{.Workspace}}`
- Workspace folder: `{{.WorkspaceDir}}`

{{if .MapURL}}## Before every Job: pull the Map

Run once, before any Playbook:

```sh
if [ -d {{.CheckoutDirShell}}/.git ]; then git -C {{.CheckoutDirShell}} pull --ff-only; else git clone {{.MapURLShell}} {{.CheckoutDirShell}}; fi
```

The Workspace folder is `{{.WorkspaceDir}}` (call it `<map>`). It holds `INDEX.md`, `units/<unit>.md`, `repositories/<name>.md`, `domains/<domain>.md` and `map.json`. In `INDEX.md`, a Unit's Domain column rolls up its direct Domains and its Components' Domains; the Unit page and `map.json` keep the exact attachment level. If the pull fails, say so and stop; never work from a stale or missing Map silently.
{{else}}## Before every Job: check the local Map

This Map is local-only: there is no remote copy or CI refresh.

Run once, before any Playbook:

```sh
scan_time=$(stat -c %y {{.WorkspaceDirShell}}/.atlas-scan 2>/dev/null || stat -f '%Sm' -t '%Y-%m-%dT%H:%M:%S' {{.WorkspaceDirShell}}/.atlas-scan 2>/dev/null)
if [ -n "$scan_time" ]; then printf 'Map last scan: %s\n' "$scan_time"; else echo 'Map scan time unknown'; fi
```

Report the Map's last scan time in one line. `.atlas-scan` carries it as the file modification time, so refreshing the marker never changes otherwise deterministic Map content. If the file is missing or the time is more than 24 hours old, say the local Map is old and include that in Unknowns.

The Workspace folder is `{{.WorkspaceDir}}` (call it `<map>`). It holds `INDEX.md`, `units/<unit>.md`, `repositories/<name>.md`, `domains/<domain>.md` and `map.json`. If `map.json` is missing, say so and stop; never work from a missing Map silently.
{{end}}

Rules for every Playbook:

- Read only the Map and the files it links. Never scan or edit product Repositories to answer.
- Every fact in the Map is tagged Extracted or Inferred. Say which you relied on.
- Do not guess. Anything the Map does not show goes under Unknowns.
- Never edit the Map. Corrections go through Descriptors in the product Repositories.

## Playbook 1: Discovery

Input: a work description (feature, integration, refactoring or extension).

1. Read `<map>/INDEX.md`. Pick candidate Units, and Components inline under them, by matching the description to names, Domains and Capabilities.
2. Open each candidate's `<map>/units/<unit>.md`: Unit profile (purpose, Capabilities, Concepts), Interfaces, Relationships, Entry points. Drop candidates the profile rules out; add Units the Relationships point to.
3. Check `<map>/domains/<domain>.md` for Domains the work spans.
4. End with the Units, Components and Repositories involved, one line each with why. Repositories come from each Unit's page and `<map>/repositories/<name>.md`, including Repositories that only hold its Deployment.

## Playbook 2: Impact analysis

Input: a Unit, Component or Interface that will change.

1. Direct users: Units whose page lists it under Calls, Depends on, Bundles, Publishes / Consumes (same Topic) or Shares data store (same store), or the Interface it provides.
2. Client libraries are see-through. The Service unit's page lists them under "Wrapped by (Client libraries)" (and the library's page under "Wraps"; also `wraps` / `wrappedBy` in `map.json`). When a direct user is such a Client library, its users count as direct users of the API, written "via `orders-client` 2.3" (library and Pin).
3. Indirect users: users of the direct users, up to two hops. Mark each as indirect and say through which Unit. Stop at two hops.
4. Pins: for every user, the Pin it holds (package version or published contract version). A user pinned to an old version is not affected until it moves; say so.
5. List Unresolved uses that could be users and Stale unit profiles you relied on.

Output: direct users (with Pins), indirect users (marked, with the route), Pins summary, caveats.

## Playbook 3: Scope definition

Input: a work description. Run Discovery, then Impact analysis for each Interface or Library unit the work changes. Produce a Scope brief that starts with one line naming the commit SHA the Map was built from (the "Last scanned SHA" of the Repositories it relies on), then exactly these five sections:

1. **Units and Components touched**: each marked modify, extend or new.
2. **Interfaces changed or added**: with their users (direct, then indirect, with Pins).
3. **Entry points to start from**: routes, handlers, consumers, exported APIs or commands from the Unit pages.
4. **Repositories involved**: from Discovery.
5. **Unknowns**: Unresolved uses, Stale unit profiles, and Inferred facts the brief relies on. Write "None" only when there truly are none.

## Enrichment

To write or refresh Unit profiles, use the `/atlas-enrich` command.
