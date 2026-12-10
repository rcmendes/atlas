# CI workflow template

Atlas ships as one static binary per platform. `templates/atlas-map.yml` is a GitHub Actions workflow that installs a pinned Atlas release binary with `install.sh` — no Go toolchain needed — and keeps a Map current. Cutting a release is pushing a `v*` tag; see [docs/install.md](./install.md).

## Map repository layout

One Map repository per owner, one folder per Workspace:

```
map-repo/
  .github/workflows/atlas-map.yml   # copy of templates/atlas-map.yml
  personal/workspace.yaml
  work/workspace.yaml
```

Each `workspace.yaml` lists its Repositories by remote URL. The workflow asks Atlas for the list (`atlas repos --workspace <dir>` parses `workspace.yaml`, so any git host and URL form works) and clones each one (default branch only), then runs `atlas scan` per Workspace folder, which writes the Map into that folder.

## Behaviour

- Runs nightly and on manual dispatch (`workflow_dispatch`).
- API-mode Enrichment (`atlas enrich run`) runs only when the `ANTHROPIC_API_KEY` secret is set and the Workspace configures `enrichment:`. Without a key, only the scan runs and Agent mode stays available.
- Commits the Map directly to the Map repository's default branch ("Update Map"); corrections go through Descriptors, never by editing the Map.

## Setup

1. Copy the template into the Map repository's `.github/workflows/` and set `ATLAS_VERSION` to the Atlas release to install (a pinned tag, never `@latest`).
2. Add secret `ATLAS_CLONE_TOKEN` (read access to every listed Repository) if any are private.
3. Optionally add `ANTHROPIC_API_KEY`; if `enrichment.api_key_env` names another variable, rename it in the template's `env`.
