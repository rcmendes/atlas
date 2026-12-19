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
atlas [-C <dir>] <command> ...                    # -C runs the command as if started in <dir>
atlas setup [<root>] [--name <name>] [--harness claude|codex|devin] [--yes]
                                                  # write workspace.yaml, list the Workspace, install
                                                  # the skill, scan, and prepare the Map repository
atlas join <url|dir> [--name <name>] [--harness claude|codex|devin]
                                                  # read a Map kept elsewhere (a teammate's, or a
                                                  # folder) and install the skill
atlas publish [<workspace>] (<url> | --github <owner>/<name>) [--yes]
                                                  # push a local Map to a remote after an explicit yes
atlas scan [<workspace>] [--root <dir>]           # scan the clones and write the Map; commits it
                                                  # in a dedicated Map repository
atlas clone [<workspace>] [--root <dir>] [--profile <name>]
                                                  # clone the missing Core Repositories; --root records the clone folder
atlas sync [<workspace>] [--root <dir>] [--profile <name>]
                                                  # clone the missing ones, then fast-forward each clone's current
                                                  # branch; a clone with uncommitted changes, a detached HEAD, a
                                                  # diverged branch or no upstream is skipped and named
atlas repos [<workspace>] [--profile <name>]      # list the Workspace's Repository remote URLs, or one profile's (for CI)
atlas enrich [<workspace>] [--all] [--unit <key>]... # headless API-mode Enrichment
atlas enrich pending|apply ...                    # Agent mode, driven by /atlas-enrich
atlas install [--harness claude|codex|devin]      # install or refresh the skill and /atlas-enrich
atlas benchmark cases|sample|hide|score           # measure Discovery quality on past Requirements
atlas view [<workspace>] [--port <n>] [--no-open]
                                                  # serve the read-only Map view on 127.0.0.1 until Ctrl-C:
                                                  # Relationship graph, Unit index, detail pane, impact filter
atlas version                                     # print the release version and commit
atlas doctor [<workspace>]                        # check the install, print a fix per failure
```

A command works on the Workspace you name, or else on the one the current folder belongs to: a Map folder, a clone of one of its Repositories, or its folder of clones.

`atlas setup` leaves a dedicated Map as a local git repository. A local Map stays on this machine — no sharing, no CI refresh — but is still versioned: `atlas scan` and `atlas enrich` commit every refresh there, so each one is a reviewable commit. They never commit into an In-Repository Map's host Repository. Publishing it later is one command, `atlas publish <url>`, which pushes the existing history and updates the Workspace list. `atlas publish` sends the Map — which names Repositories and Units and may be private — only after you type an explicit `yes` (or pass `--yes` in scripts); `--github` creates a private repository through the `gh` CLI.

Scans emit structured logs (`scan started`, `scan completed`, warnings for missing clones or unavailable pull-request history) on stderr. When stderr is a terminal, a scan ends with a per-Repository table (Units found, Components and warnings, including why a Repository yielded zero Units) plus the next Enrichment step and the number of Units lacking a Unit profile; pipes and files receive only the structured logs.

When the Map folder is inside one of the Workspace's Repositories — for example `<product>/.atlas/` — `--root` can be omitted: Atlas verifies that the host Repository's `origin` is the same remote listed in `workspace.yaml`, then scans the host's parent folder, so sibling Repositories of a multi-repo product are still found. The in-Repository Map folder is never extracted, and commits that touch only it neither move the scanned SHA nor cite Requirements nor stale Unit profiles.

## Quickstart

### 1. Install the binary

```bash
curl -fsSL https://raw.githubusercontent.com/rcmendes/atlas/main/install.sh | sh
atlas version
```

The script installs the release binary for your platform into `~/.local/bin` and verifies its checksum. Pin a release, change the prefix or build from source with [docs/install.md](./docs/install.md).

### 2. Run `atlas setup`

`atlas setup` writes `workspace.yaml`, scans, prepares the Map home and installs the skill. Pick the form that matches your Repository layout.

**In-Repository Map — the default for a mono-repo product**

```bash
atlas setup ~/code/my-product
```

Use this when the setup root is itself one git Repository. The Map lives in `<repository>/.atlas/` and is versioned and shared with that Repository. Setup writes `.atlas/workspace.yaml`, scans with the in-Repository root inference, and installs the Workspace-agnostic skill. It never creates a nested Map repository and never commits into your product Repository — review and commit `.atlas/` yourself. Because this Map needs no separate home, there is nothing to publish.

**Dedicated Map repository — for a folder of sibling clones**

```bash
atlas setup ~/code/my-product --name my-product
```

Use this when the setup root's direct children are git clones. The Map folder is `~/.atlas/my-product`, and it is itself the root of the dedicated Map repository. Setup prints one plan — the Repositories it found, internal orgs, a detected Requirement pattern, the agent harnesses it will install the skill into, and where the Map goes — then asks `Proceed? [Y/n]` once (`--yes` skips the question; `--harness` limits the harnesses). The Map starts as a local git repository; setup ends by printing the command that shares it:

```bash
atlas publish my-product git@github.com:you/my-product-map.git   # an existing empty remote
atlas publish my-product --github you/my-product-map            # or create a private one with gh
```

A published Map can be shared and refreshed by CI, and a later `atlas setup` pushes the refreshed Map there. A local-only Map still has git history, but is not shared or refreshed away from this machine.

### 3. Use a Map kept outside the current Repository

When an agent works in a Repository that does not itself contain `.atlas/`, join the Map:

```bash
# A dedicated Map repository, or a product Repository with an In-Repository Map in .atlas
atlas join git@github.com:you/my-product-map.git

# A local Map home is also accepted, as a folder
atlas join ~/maps/my-product-map
```

This records the Workspace in `~/.atlas/workspaces.yaml` and installs the skill. The Map folder is the home's root when `workspace.yaml` sits there, else its `.atlas` folder. The skill matches the current Repository's `origin` against the list, clones or pulls a remote home under `~/.atlas/<name>/`, and reads the Map there. Remote URLs are validated with `git ls-remote` before anything is written.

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

**Upgrading from v0.16?** `atlas init`, `atlas map init`, `install --map` and the `--workspace` and `scan --commit` flags are gone; each now prints its replacement. Re-run `atlas setup <folder of clones> --name <workspace>` once per Workspace: it moves `~/.atlas/<name>/<name>` up to `~/.atlas/<name>` with its git history, lists the Workspace and installs the one skill that serves every Workspace. `atlas doctor` points out a machine that still needs it.

The individual commands remain useful for scripted or unusual layouts; see the command reference above and the behavior contract in [docs/design.md](./docs/design.md).

## Benchmark

`atlas benchmark` builds cases from past Requirements and the Repositories and Components they actually touched, then scores what Discovery finds — and what it wrongly adds. The scored Requirement is hidden from Requirement history during scoring, sibling Requirements can be hidden by ID or prefix, and `sample` prints case IDs only so the case list never enters the agent's view.

## CI

`templates/atlas-map.yml` is a GitHub Actions template that clones the Workspace's Core Repositories (via `atlas clone`), scans default branches nightly and on manual dispatch, runs API-mode Enrichment when a key is configured, and commits the Map directly — pin `ATLAS_VERSION` to a released tag.

## Develop

```bash
go build ./...
go test ./...
```

Two test seams cover the codebase: Extractor fixtures (small file trees, no git) and the `atlas` CLI on fixture Workspaces (real git repositories, real commits). See the Testing Decisions in [docs/design.md](./docs/design.md).

## Status

v1. The agreed scope, open questions and out-of-scope list are in [docs/design.md](./docs/design.md); ecosystem coverage grows through the Extractor port — v2 candidates are Maven, Gradle, proto/gRPC, Kubernetes, Terraform and Python.
