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
atlas init --root <dir> [--workspace <dir>] [--force]
                                                  # generate workspace.yaml from a folder of clones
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
atlas install [--map <url>] --workspace <name|dir> [--harness claude|codex|devin]
atlas benchmark cases|sample|hide|score           # measure Discovery quality on past Requirements
atlas version                                     # print the release version and commit
atlas doctor                                      # check the install, print a fix per failure
```

For a dedicated Map home, `atlas map init` makes the Workspace folder a git repository and commits its contents. `--local` keeps the Map on this machine only — no sharing, no CI refresh — but still versioned, so `atlas scan --commit` works and every refresh is a reviewable commit; adding a remote later is one command (`atlas map init --remote <url>`), which pushes the existing history and updates the installed skills. `--remote` and `--github` publish the Map — which names Repositories and Units and may be private — only after you type an explicit `yes` (or pass `--yes` in scripts); `--github` creates a private repository through the `gh` CLI.

Scans emit structured logs (`scan started`, `scan completed`, warnings for missing clones or unavailable pull-request history) on stderr. When stderr is a terminal, a scan ends with a per-Repository table (Units found, Components and warnings, including why a Repository yielded zero Units) plus the next Enrichment step and the number of Units lacking a Unit profile; pipes and files receive only the structured logs.

When the Workspace folder is inside one of its own Repositories — for example `<product>/.atlas/` — `--root` can be omitted: Atlas verifies that the host Repository's `origin` is the same remote listed in `workspace.yaml`, then scans the host's parent folder, so sibling Repositories of a multi-repo product are still found. The in-Repository Map folder is never extracted, and commits that touch only it neither move the scanned SHA nor cite Requirements nor stale Unit profiles.

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/rcmendes/atlas/main/install.sh | sh
```

The script downloads the release binary for your platform (darwin/linux, arm64/amd64), verifies its checksum and installs to `~/.local/bin`; pin a release with `ATLAS_VERSION=v0.1.0`. If the install directory is not on PATH in your login shell, `atlas doctor` prints the exact fix. Releases are tagged builds (`git tag v0.x.y && git push --tags`); details in [docs/install.md](./docs/install.md) and [ADR-0006](./docs/adr/0006-install-script-over-homebrew-tap.md).

## Quickstart

One command does everything below for a folder of sibling clones:

```bash
atlas setup ~/code/my-product [--name <workspace>] [--map <url> | --local] [--harness claude,codex] [--yes]
```

It shows the repositories found, then asks (Enter takes the default) where the Map lives (default: local, or the remote it already has) and which harnesses to install into, and then runs `init`, `scan`, `map init` and `install`, ending with a per-Repository summary and the next step (`/atlas-enrich`). `--yes` takes every default. Re-running updates `workspace.yaml` and the Map in place and keeps an existing remote. The steps below are the same pieces, run by hand.

When the setup root is itself one git Repository — a mono-repo product root, or any folder inside one that does not itself hold clones — setup uses the in-Repository Map instead: `workspace.yaml` and the Map land in `<root>/.atlas`, the scan runs with the same root inference as `atlas scan --workspace <root>/.atlas`, and the installed skill is the Workspace-agnostic one that finds `.atlas/` from the checkout. There is no dedicated Workspace folder, no Map repository and nothing to publish — the Map is versioned and shared with the Repository itself, so `--map` and `--local` are refused and setup never commits into the product Repository; commit `.atlas/` yourself. Interactive mode asks before writing, `--yes` takes the default, and re-running converges on the same result.

Generate `workspace.yaml` from a folder whose direct children are clones:

```bash
atlas init --root ~/code --workspace ~/code/my-workspace
```

`init` reads each clone's `origin` URL, skips folders that are not clones or have no origin (and lists them), infers `internal.git_orgs` when a strict majority of remotes share an organisation, and marks likely Knowledge repositories (PRD, glossary or ADR folders) in the generated file. It reports every inference on stdout. If `workspace.yaml` already exists it prints a diff and refuses to overwrite it unless `--force` is passed. Requirement matching and API-mode Enrichment remain commented examples for the user to enable.

The generated file looks like:

```yaml
repositories:
  - git@github.com:acme/platform.git
  - https://github.com/acme/billing.git
internal:
  git_orgs: [acme]
knowledge:
  - git@github.com:acme/product-docs.git
# requirements:
#   pattern: 'REQ-\d+'
# enrichment:
#   provider: anthropic
```

Scan the same folder of clones and read the result:

```bash
go run ./cmd/atlas scan --root ~/code/my-workspace
```

When `--workspace` is omitted, the Map lands in `~/.atlas/<name>/<name>/` as `INDEX.md`, `units/`, `repositories/`, `domains/` and the canonical `map.json`. `<name>` is `--name` when given, otherwise the `--root` folder's name (`my-workspace` in the example above). Pass `--workspace <dir>` to write the same layout anywhere else.

Install the agent skill into every harness found on the machine (or pick with `--harness`):

```bash
atlas install --map https://github.com/you/maps.git --workspace my-workspace
```

`atlas install --workspace <name>` uses the same default Workspace folder, `~/.atlas/<name>/<name>/`. With `--map`, the Workspace folder itself is the local clone of the Map repository — a dedicated Map repository has the Workspace folder as its git root — and the skill pulls it before each Job. A remote `--map` URL is validated with a time-boxed `git ls-remote` before install writes or rewrites any config; a URL that does not resolve fails the install with no skill or registry change. If the scan wrote the Workspace somewhere else, pass that absolute or `~/` path to `atlas install --workspace`; the installed skill uses exactly that folder, so the skill and CLI cannot disagree.

For a solo, local-only Map, omit `--map`:

```bash
atlas install --workspace my-workspace
```

The skill then reads the Workspace folder in place, says that the Map is local-only, and skips clone/pull plus commit/push. Each scan of a Map without a git remote writes `.atlas-scan` beside `map.json` as a constant-content marker whose file modification time is the last scan time, so the marker itself does not churn the Map. The skill reports that time and treats the Map as old when it is missing or more than 24 hours old. Nothing is added to your product Repositories.

`atlas doctor` checks the binary, tools, installed harness files, every Workspace it finds and every Workspace registered in `~/.atlas/workspaces.yaml`. A Workspace-specific remote Map must answer `git ls-remote`, and its repository root must be the configured Workspace folder of a dedicated Map (including `workspace.yaml`). A registered remote Map home must also resolve and contain its configured Workspace path — `.` for a dedicated Map whose root is the Workspace folder, or the `--path` folder such as `.atlas` for an in-Repository Map; doctor inspects shallow, time-boxed clones rather than trusting local caches. When the scan root can be inferred from an in-Repository Map, doctor fails with a clone fix for each `workspace.yaml` Repository missing under it. Because an explicit scan `--root` is not recorded, other layouts produce an explicit non-blocking warning that the clone check cannot run rather than a misleading pass.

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
