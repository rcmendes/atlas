# CI workflow template

Atlas ships as one static binary per platform. `templates/atlas-map.yml` is a GitHub Actions workflow that installs a pinned Atlas release binary with `install.sh` — no Go toolchain needed — and keeps a Map current. Cutting a release is pushing a `v*` tag; see [docs/install.md](./install.md).

## Map repository layouts

The canonical dedicated Map repository is one repository per Workspace: the Workspace folder itself is the git root, with `workspace.yaml` at that root. Copy the workflow into that repository:

```
my-product-map/
  .github/workflows/atlas-map.yml   # copy of templates/atlas-map.yml
  workspace.yaml
```

A Map home holding several Workspaces also works; the template scans every immediate child folder with a `workspace.yaml`:

```
map-repo/
  .github/workflows/atlas-map.yml
  personal/workspace.yaml
  work/workspace.yaml
```

Each `workspace.yaml` lists its Repositories by remote URL. The workflow asks Atlas for the list (`atlas repos --workspace <dir>` parses `workspace.yaml`, so any git host and URL form works) and clones each one (default branch only), then runs `atlas scan` per Workspace folder, which writes the Map into that folder.

## In-Repository Map

Set `MAP_HOME` in the template to the Map folder (for example `.atlas`) and put the workflow in the host Repository's `.github/workflows/`. The folder holds one Workspace's files directly (`workspace.yaml`, `INDEX.md`, `units/`, ...). The job checks the host out, clones the other Repositories in `workspace.yaml` beside it, runs `atlas scan --workspace <MAP_HOME>`, and commits only that folder with a `[skip ci]` message. With `MAP_HOME: "."` (default) the Map repository behaviour above is unchanged.

## Behaviour

- Runs nightly and on manual dispatch (`workflow_dispatch`).
- API-mode Enrichment (`atlas enrich run`) runs only when the `ANTHROPIC_API_KEY` secret is set and the Workspace configures `enrichment:`. Without a key, only the scan runs and Agent mode stays available.
- Makes no commit when nothing changed.
- Commits the Map directly to the hosting repository's default branch ("Update Map", with `[skip ci]` for an in-Repository Map); corrections go through Descriptors, never by editing the Map.

## Setup

1. Copy the template into the `.github/workflows/` of the repository that hosts the Map (the dedicated Map repository, or the product Repository for an in-Repository Map) and set `ATLAS_VERSION` to the Atlas release to install (a pinned tag, never `@latest`).
2. Add secret `ATLAS_CLONE_TOKEN` (read access to every listed Repository) if any are private.
3. Optionally add `ANTHROPIC_API_KEY`; if `enrichment.api_key_env` names another variable, rename it in the template's `env`.
