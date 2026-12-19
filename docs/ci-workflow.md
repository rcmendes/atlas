# CI workflow template

Atlas ships as one static binary per platform. `templates/atlas-map.yml` is a GitHub Actions workflow that installs a pinned Atlas release binary with `install.sh` — no Go toolchain needed — and keeps a Map current. Cutting a release is pushing a `v*` tag; see [docs/install.md](./install.md).

## Map repository layouts

A dedicated Map repository holds one Workspace, with `workspace.yaml` at its root ([ADR-0010](./adr/0010-one-skill-finds-every-workspace-through-the-workspace-list.md)). Copy the workflow into that repository:

```
my-product-map/
  .github/workflows/atlas-map.yml   # copy of templates/atlas-map.yml
  workspace.yaml
```

`workspace.yaml` lists the Repositories by remote URL. The workflow runs `atlas -C <dir> clone --root <folder>`, the same command used on a laptop, to clone each Core Repository missing from the folder (a full clone with every branch, checked out on its default branch), then runs `atlas -C <dir> scan`, which writes the Map and commits it. API-mode Enrichment commits the same way, so the job only pushes.

## In-Repository Map

Set `MAP_HOME` in the template to the Map folder (for example `.atlas`) and put the workflow in the host Repository's `.github/workflows/`. The folder holds one Workspace's files directly (`workspace.yaml`, `INDEX.md`, `units/`, ...). The job checks the host out, clones the other Repositories in `workspace.yaml` beside it, runs `atlas -C <MAP_HOME> scan`, and commits only that folder with a `[skip ci]` message: Atlas never commits into the host Repository itself.

## Behaviour

- Runs nightly and on manual dispatch (`workflow_dispatch`).
- API-mode Enrichment (`atlas enrich`) runs only when the `ANTHROPIC_API_KEY` secret is set and the Workspace configures `enrichment:`. Without a key, only the scan runs and Agent mode stays available.
- Makes no commit when nothing changed.
- Sets the git identity (`atlas[bot]`) before scanning, so the commits Atlas makes carry it.
- Pushes the Map directly to the hosting repository's default branch (scan and Enrichment commits for a dedicated Map repository, one "Update Map [skip ci]" commit for an in-Repository Map); corrections go through Descriptors, never by editing the Map.

## Setup

1. Copy the template into the `.github/workflows/` of the repository that hosts the Map (the dedicated Map repository, or the product Repository for an in-Repository Map) and set `ATLAS_VERSION` to the Atlas release to install (a pinned tag, never `@latest`).
2. Add secret `ATLAS_CLONE_TOKEN` (read access to every listed Repository) if any are private. The job uses it only to clone them; the Map push keeps the workflow's own token.
3. Optionally add `ANTHROPIC_API_KEY`; if `enrichment.api_key_env` names another variable, rename it in the template's `env`.
