<div align="center">

# 🗺️ Atlas

### The Map your coding agents actually read.

**One binary. One Workspace of git Repositories. A Map of Units, Interfaces and Relationships.**

[![Go](https://img.shields.io/badge/go-1.27-00ADD8?logo=go)](https://go.dev)
[![Status](https://img.shields.io/badge/status-v1-8a2be2)](./docs/design.md)

</div>

Atlas scans a Workspace of git Repositories and writes a **Map**: plain Markdown and JSON files committed to a Map home in git — either a dedicated Map repository or `.atlas/` inside one of the Workspace's Repositories. The Map lists every Unit (Service, Library, Tool, App) with its Components, Interfaces provided and used, Relationships, Entry points, Deployments, Domains and Requirement history — every fact tagged *Extracted* or *Inferred* and stamped with the Repository and commit SHA it came from.

An `atlas` skill, installed into each harness you use (Claude Code, Codex, Devin), gives your agent three Playbooks — **Discovery**, **Impact analysis** and **Scope definition** — that read a local clone of the Map. Instead of rediscovering which Repositories a feature touches, which Units talk to each other, and what a change can break, the agent starts from a map that is already built.

**1 binary · 0 daemons · plain Markdown + JSON · works with the agent you already use**

The agreed design is in [docs/design.md](./docs/design.md); vocabulary in [GLOSSARY.md](./GLOSSARY.md); decisions in [docs/adr/](./docs/adr/).

## Why Atlas

Symbol-level tools (codegraph, graphify, GitNexus) tell an agent *what is in a file*. Atlas tells it *how the system fits together*: which Units exist, which Components inside a modular monolith own which behaviour, which Interfaces cross Repository boundaries, which pins couple consumers to providers at specific versions, and which Requirements shaped each Unit over time.

| The usual problem | Atlas's answer |
| --- | --- |
| Every new feature re-explores the whole Workspace | A committed Map answers "which Repositories does this touch?" before the agent writes code |
| Impact analysis misses indirect users and pinned contracts | Relationships, Pins and Requirement history are derived facts, not guesses |
| Unit profiles drift or get rewritten every scan | Profiles persist in the Map repository, carry forward, and go stale only when their Extracted facts change |
| Enrichment needs an API key or burns agent quota unpredictably | Two modes, one schema: headless API mode or Agent mode through your own subscription |
| The Map is a black box nobody can review | It is Markdown and JSON in Git — diffable, reviewable, auditable |
| Scanning is slow or non-deterministic | Deterministic output order: unchanged facts produce no diff |

## What gets mapped

v1 covers personal-stack ecosystems, each behind one Extractor port ([ADR-0004](./docs/adr/0004-extractor-port.md)):

- **Cargo** — workspaces, path and git dependencies (Components = workspace members)
- **Go modules**, **npm** (Node and Bun, including workspaces), **Flutter/pub**, **Tauri**
- **Dockerfiles** — Service signal and shallow Deployments
- **OpenAPI** — provided and used HTTP Interfaces
- **Convention rules** — house conventions (e.g. pinned contracts) declared in `workspace.yaml`
- **Descriptors** — `.atlas.yaml` (and Backstage `catalog-info.yaml`) state or correct Units, Components, Domains and owners; they always win over heuristics
- **Knowledge repositories** — `GLOSSARY.md` grounds Enrichment vocabulary, and product areas under `docs/product/areas/` infer token-matching Domains on Component paths or whole Units; those matches are marked *Inferred* and Descriptors can correct them

Every scan also derives: Interface matching (contracts first, then config heuristics, else an honest *Unresolved use*), Internal-vs-External classification, Client-library see-through (`via <client> <version>`), Bundles, Publishes/Consumes Topics, shared data stores, aliases for moved keys, and Requirement history from pull requests and commit messages.

## Commands

```text
atlas setup <root> [--name <name>] [--map <url> | --local] [--harness claude|codex|devin] [--yes]
                                                  # init, scan, prepare the Map home and install the skill
atlas init [--root <dir>] [--workspace <dir>] [--force]
                                                  # generate workspace.yaml from clones, or for one Repository
atlas scan [--root <dir>] [--name <name>] [--workspace <dir>] [--commit]
                                                  # scan a folder of clones, write the Map; --root is
                                                  # optional for a Map inside one of its Repositories;
                                                  # --commit records it in the Map repository
atlas map init [--workspace <dir>] (--local | --remote <url> | --github <owner>/<name>) [--yes]
                                                  # turn the Workspace folder into the Map repository,
                                                  # locally or published after an explicit yes
atlas repos [--workspace <dir>]                   # list the Workspace's Repository remote URLs (for CI)
atlas enrich pending [--all] [--unit <key>]... [--workspace <dir>]  # JSON list of Units needing a Unit profile (Agent mode)
atlas enrich apply <unit> [--workspace <dir>]     # write one Unit profile from stdin (Agent mode)
atlas enrich run [--all] [--unit <key>]... [--workspace <dir>]      # headless API-mode Enrichment
atlas install [--map <url>] --workspace <name|dir> [--name <name>] [--harness claude|codex|devin]
atlas install --map <url|dir> [--path <folder>]   # register a Map kept outside the current Repository
atlas benchmark cases|sample|hide|score           # measure Discovery quality on past Requirements
atlas version                                     # print the release version and commit
atlas doctor                                      # check the install, print a fix per failure
```

For a dedicated Map home, `atlas map init` makes the Workspace folder a git repository and commits its contents. `--local` keeps the Map on this machine only — no sharing, no CI refresh — but still versioned, so `atlas scan --commit` works and every refresh is a reviewable commit; adding a remote later is one command (`atlas map init --remote <url>`), which pushes the existing history and updates the installed skills. `--remote` and `--github` publish the Map — which names Repositories and Units and may be private — only after you type an explicit `yes` (or pass `--yes` in scripts); `--github` creates a private repository through the `gh` CLI.

Scans emit structured logs (`scan started`, `scan completed`, warnings for missing clones or unavailable pull-request history) on stderr. When stderr is a terminal, a scan ends with a per-Repository table (Units found, Components and warnings, including why a Repository yielded zero Units) plus the next Enrichment step and the number of Units lacking a Unit profile; pipes and files receive only the structured logs.

When the Workspace folder is inside one of its own Repositories — for example `<product>/.atlas/` — `--root` can be omitted: Atlas verifies that the host Repository's `origin` is the same remote listed in `workspace.yaml`, then scans the host's parent folder, so sibling Repositories of a multi-repo product are still found. The in-Repository Map folder is never extracted, and commits that touch only it neither move the scanned SHA nor cite Requirements nor stale Unit profiles.

## Quickstart

### 1. Install the binary

```bash
curl -fsSL https://raw.githubusercontent.com/rcmendes/atlas/main/install.sh | sh
atlas version
```

The script installs the release binary for your platform into `~/.local/bin` and verifies its checksum. Pin a release, change the prefix or build from source with [docs/install.md](./docs/install.md).

### 2. Run `atlas setup`

`atlas setup` chains init, scan, Map-home preparation and skill installation. Pick the form that matches your Repository layout.

**In-Repository Map — the default for a mono-repo product**

```bash
atlas setup ~/code/my-product
```

Use this when the setup root is itself one git Repository. The Map lives in `<repository>/.atlas/` and is versioned and shared with that Repository. Setup writes `.atlas/workspace.yaml`, scans with the in-Repository root inference, and installs the Workspace-agnostic skill. It never creates a nested Map repository and never commits into your product Repository — review and commit `.atlas/` yourself. Because this Map needs no separate home, `--map` and `--local` do not apply.

**Dedicated Map repository — for a folder of sibling clones**

```bash
atlas setup ~/code/my-product --name my-product
```

Use this when the setup root's direct children are git clones. The Workspace folder is `~/.atlas/my-product/my-product`; that folder itself is the dedicated Map repository root. Setup asks whether to keep the Map local or publish it, and which agent harnesses to install into. Choose explicitly with `--local` or `--map <url>`; `--yes` takes the defaults:

```bash
atlas setup ~/code/my-product --name my-product --map git@github.com:you/my-product-map.git
```

Create the empty private remote before using `--map`. A published Map can be shared and refreshed by CI. A local-only Map still has git history, but is not shared or refreshed away from this machine.

### 3. Use a Map kept outside the current Repository

When an agent works in a Repository that does not itself contain `.atlas/`, register the Map home with the no-`--workspace` form:

```bash
# Dedicated Map repository: workspace.yaml is at the repository root, so --path defaults to "."
atlas install --map git@github.com:you/my-product-map.git

# In-Repository Map: the Map folder inside the product Repository is .atlas
atlas install --map git@github.com:you/my-product.git --path .atlas

# A local Map home is also accepted, as an absolute folder
atlas install --map /absolute/path/to/my-product-map
```

This records the Workspace in `~/.atlas/workspaces.yaml`; on a machine without a Workspace-specific install, it also writes the Workspace-agnostic skill. That skill matches the current Repository's `origin` against the registry, clones or pulls a remote home under `~/.atlas/<name>/`, and reads `<home>/<path>` as the Map. Remote URLs are validated with `git ls-remote` before anything is written.

### 4. Enrich the Map

Open a checkout in your agent and run `/atlas-enrich` (or invoke the `atlas-enrich` skill in a harness without slash commands). It fills in missing or stale Unit profiles through Agent-mode Enrichment. For an in-Repository Map, run it on a clean checkout of the default branch; it commits only the Map folder.

### 5. Ask for the first Discovery or Scope brief

```text
Use the atlas skill to run Discovery for "add payment retries". Which Units, Components and Repositories are involved?
```

Then ask for the planning artifact:

```text
Use the atlas skill to write a Scope brief for "add payment retries".
```

The Scope brief format is defined in [docs/design.md](./docs/design.md): Units and Components touched, Interfaces changed or added, Entry points, Repositories involved, and Unknowns.

### 6. Refresh the Map with CI

Copy [templates/atlas-map.yml](./templates/atlas-map.yml) into the repository that hosts the Map, following [docs/ci-workflow.md](./docs/ci-workflow.md). Use `MAP_HOME: "."` for a dedicated Map repository or the Map folder (usually `.atlas`) for an in-Repository Map, and pin `ATLAS_VERSION` to a released tag.

### 7. Troubleshoot

Run [`atlas doctor`](./docs/install.md#troubleshoot-with-atlas-doctor). It checks the binary on PATH, required tools, installed harness files, registered Map homes, remote resolution, Workspace folders and clone coverage, printing a fix for each failure.

The individual commands remain useful for scripted or unusual layouts; see the command reference above and the behavior contract in [docs/design.md](./docs/design.md).

## Benchmark

`atlas benchmark` builds cases from past Requirements and the Repositories and Components they actually touched, then scores what Discovery finds — and what it wrongly adds. The scored Requirement is hidden from Requirement history during scoring, sibling Requirements can be hidden by ID or prefix, and `sample` prints case IDs only so the case list never enters the agent's view.

## CI

`templates/atlas-map.yml` is a GitHub Actions template that clones the Workspace's Repositories (via `atlas repos`), scans default branches nightly and on manual dispatch, runs API-mode Enrichment when a key is configured, and commits the Map directly — pin `ATLAS_VERSION` to a released tag.

## Develop

```bash
go build ./...
go test ./...
```

Two test seams cover the codebase: Extractor fixtures (small file trees, no git) and the `atlas` CLI on fixture Workspaces (real git repositories, real commits). See the Testing Decisions in [docs/design.md](./docs/design.md).

## Status

v1. The agreed scope, open questions and out-of-scope list are in [docs/design.md](./docs/design.md); ecosystem coverage grows through the Extractor port — v2 candidates are Maven, Gradle, proto/gRPC, Kubernetes, Terraform and Python.
