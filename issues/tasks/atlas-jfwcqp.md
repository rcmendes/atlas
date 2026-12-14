---
title: 'Atlas v1: map personal-stack Workspaces for agent Discovery, Impact analysis and Scope definition'
status: done
key: ATLAS-1
resolution: completed
type: epic
priority: medium
reporter: rodrigomendes
source_key: spec-atlas-v1
created_at: 2026-12-09T17:06:26.910598Z
updated_at: 2026-12-11T21:46:04.139790Z
resolved_at: 2026-12-09T21:42:34.961216Z
---

## Problem Statement

When I start a new feature, integration, refactoring or extension of an existing component, my coding agent (Claude Code, Codex or Devin Desktop) has to rediscover the system every time: which Repositories exist, which Software units they hold, what each Unit does, which Components inside a Unit own which behaviour, and how Units talk to each other through APIs, Topics, shared libraries and data stores. Discovery, Impact analysis and Scope definition across several Repositories are slow, inconsistent and easy to get wrong, especially when a feature lands inside a modular monolith, crosses a pinned contract, or touches a library consumed by git tag at different versions. Existing tools (GitNexus, graphify, codegraph) work at symbol level, and none models Units or links Repositories in a way I can use for both personal and work code (ADR-0001).

## Solution

Atlas, a single-binary CLI, scans a Workspace of git Repositories and writes a Map: plain Markdown and JSON files committed to a Map repository (ADR-0002). The Map lists every Unit with its Components, Unit profile, Interfaces provided and used, Relationships, Entry points, Pins, Deployments, Domains and Requirement history, each fact tagged Extracted or Inferred and stamped with the Repository and commit SHA it came from. Unit profiles are written by Enrichment, either headless with an API key or through my own agent's subscription, and persist across scans (ADR-0003). An `atlas` skill, installed into each harness, gives my agent three Playbooks (Discovery, Impact analysis, Scope definition) that read a local clone of the Map. Ecosystem support plugs in as Extractors behind one port (ADR-0004). v1 covers my personal stack: Cargo, Go modules, npm (Node and Bun), Flutter/pub, Tauri, Dockerfiles and OpenAPI. A benchmark built from past Requirements measures how well Discovery picks the right Repositories and Components.

The full agreed design is in `docs/design.md`; vocabulary in `GLOSSARY.md`.

## User Stories

### Workspace and scanning

1. As a developer, I want to define a Workspace in a `workspace.yaml` that lists Repositories by remote URL, so that the same Map can be built locally and in CI.
2. As a developer, I want to run `atlas scan --root <dir>` against a folder of clones, so that I can build the Map locally without cloning anything.
3. As a developer, I want Atlas to report any listed Repository it cannot find under the root, so that a missing clone never silently shrinks the Map.
4. As a developer, I want each scan to read only the default branch of each Repository, so that the Map reflects what is merged.
5. As a developer, I want every fact stamped with its Repository and commit SHA, so that my agent can tell when its checkout is ahead of the Map.
6. As a developer, I want Atlas never to scan or traverse anything outside the Workspace, so that third-party code never enters the Map.
7. As a developer, I want a scan to regenerate all Extracted facts while carrying Unit profiles forward, so that a scan without an API key loses nothing.
8. As a developer, I want Internal name prefixes and internal git organisations in `workspace.yaml`, so that Atlas can tell Internal dependencies from External libraries.
9. As a developer, I want a Requirement ID pattern in `workspace.yaml`, so that Atlas can build Requirement history for my own ID scheme.
10. As a developer, I want Convention rules in `workspace.yaml`, so that a house convention (such as a pinned-contract file plus release tags) becomes facts without writing an Extractor.

### Units and Components

11. As a developer, I want Atlas to detect Service, Library, Tool and App units from build manifests and Dockerfiles, so that I don't have to declare them by hand.
12. As a developer, I want each Unit keyed by its Repository's remote name plus its path inside the Repository, so that keys are unique without a naming scheme.
13. As a developer, I want each Unit to carry a Display name from its Descriptor or package name, so that people and agents can read it naturally.
14. As a developer, I want a monorepo to yield one Unit per deployable or consumable part, so that a Repository with several services is mapped correctly.
15. As a developer, I want Components detected from workspace members (for example one crate per bounded context), so that Discovery can say where inside a modular monolith a feature lands.
16. As a developer, I want each Component keyed by its Unit key plus its path, so that Components are unique and stable.
17. As a developer, I want a moved Unit or Component to keep its old key as an alias, so that links don't break after a rename.
18. As a developer, I want a client library recorded as its own Library unit that wraps a Service unit's API, so that its users are seen as users of that API.
19. As a developer, I want a Repository with no Units but with docs to be usable as a Knowledge repository, so that its glossary and product areas ground the Map.
20. As a developer, I want a Descriptor (`.atlas.yaml` at a Repository's root) that states or corrects Units, Components, Domains and owners, so that I can override what Atlas extracts or infers.
21. As a developer, I want the owning team read from the Descriptor or `CODEOWNERS` and left blank otherwise, so that ownership is never guessed.

### Interfaces and Relationships

22. As a developer, I want Interfaces a Unit provides (HTTP APIs from OpenAPI, published packages) recorded as Extracted facts, so that other Units can be matched to them.
23. As a developer, I want Interfaces a Unit uses matched first by contract files and then by configuration heuristics (base URLs, env var names), so that links are found even without contracts.
24. As a developer, I want heuristic matches marked Inferred, so that my agent weighs them accordingly.
25. As a developer, I want uses Atlas cannot match listed as Unresolved uses, so that gaps are visible instead of guessed.
26. As a developer, I want a dependency that looks Internal but has no provider in the Workspace reported as an Unresolved use, so that a missing Repository shows up.
27. As a developer, I want each user's Pin of a Library unit or a published contract recorded, so that I can see who is on an old version.
28. As a developer, I want Library units consumed by git URL and tag recognised as Internal and pinned, so that git-tag libraries are mapped like registry packages.
29. As a developer, I want Depends on, Calls, Publishes / Consumes, Shares data store and Bundles Relationships derived from Interfaces and packaging, so that my agent can read how Units connect.
30. As a developer, I want a desktop shell that packages a web build recorded as Bundles, so that a web change shows up in the desktop app's Impact analysis.
31. As a developer, I want External libraries recorded by name and Pin only, so that I can answer "who uses X version Y" without the outside world entering the Map.
32. As a developer, I want External systems (payment providers, auth providers, storage) recorded by name, so that integration work can find which Units talk to them.

### Extractors and deployment

33. As a developer, I want Cargo, Go modules, npm (Node and Bun), Flutter/pub, Tauri, Dockerfile and OpenAPI support in v1, so that my personal products can be mapped.
34. As a contributor, I want to add an ecosystem by writing one Extractor behind a single port, so that the core never changes when Atlas grows.
35. As a contributor, I want Extractors to run in three stages (Structure, Surface, Deployment) that each read the facts of earlier stages, so that framework support is written once rather than per build system.
36. As a contributor, I want several Extractors to report on the same Unit and the core to merge their facts by key, so that a Unit described by Cargo, Tauri and a Dockerfile is one Unit.
37. As a developer, I want conflicts between Extractors flagged in the Map rather than silently resolved, so that I can fix them with a Descriptor.
38. As a developer, I want facts merged with precedence Descriptor, then Extracted, then Inferred, so that human corrections always win.
39. As a developer, I want Extractors to read files only and never run builds by default, so that scans are fast, safe and need no toolchains.
40. As a developer, I want Deployment read shallowly (tool name, Units deployed, names linking Units, names of shared Topics and data stores), so that deployment config adds what matters without a full infrastructure model.

### Enrichment and Unit profiles

41. As a developer, I want each Unit to have a Unit profile (purpose, Capabilities, Concepts, owning team, stack) with a short section per Component, so that Discovery can match a feature description to Units.
42. As a developer, I want Concepts named in my Workspace's own vocabulary, read from its Knowledge repositories, so that the Map speaks the product's language.
43. As a developer, I want Domains taken from a Knowledge repository's product areas when present, so that Discovery can start broad.
44. As a developer on a subscription plan, I want `/atlas-enrich` in my own harness to write Unit profiles, so that I don't need an API key.
45. As a developer, I want `atlas enrich pending` to list the Units whose Unit profile is missing or stale, so that my agent knows what to write.
46. As a developer, I want `atlas enrich apply <unit>` to take a Unit profile as JSON on stdin and validate it against one schema, so that every mode writes the same format.
47. As a developer with an API key, I want Enrichment to run headless in API mode with a provider set in `workspace.yaml`, so that CI can keep profiles current.
48. As a developer, I want a Unit profile to go stale only when files under its Unit's path change and its Extracted facts change, so that profiles in active Repositories aren't stale after every scan.
49. As a developer, I want Stale unit profiles kept and flagged in the Map index until rewritten, so that agents see them with a warning.
50. As a developer, I want a Unit profile stated in a Descriptor never overwritten by Enrichment, so that human corrections stick.
51. As a developer, I want Atlas to record names only and never config values, and never read `.env` files, so that the Map contains no secrets.
52. As a developer, I want `enrich apply` to reject a Unit profile that looks like it contains a secret, so that Enrichment can't leak one.

### Requirement history

53. As a developer, I want Requirement IDs read from merged pull request descriptions when GitHub access is available, so that Requirement history is complete.
54. As a developer without GitHub access, I want Requirement IDs read from commit messages on default branches, with the Map saying the history is partial, so that I still get something useful.
55. As a developer, I want each Requirement attached to the Units and Components whose files its changes touched, so that Discovery can reason by analogy with past work.
56. As a developer, I want each Requirement history entry to record its source (pull request or commit), so that I know how complete it is.

### The Map

57. As an agent, I want an `INDEX.md` with one line per Unit (name, kind, Domain, Repository, Capabilities) and its Components inline, so that I can pick candidates in one read.
58. As an agent, I want a `units/<unit>.md` page per Unit with its Unit profile, Interfaces, Relationships, Entry points, Deployment and one section per Component, so that I can read one Unit in full.
59. As an agent, I want a `repositories/<name>.md` page per Repository listing its Units, default branch, last scanned SHA, owners and Deployments, with links to its own AGENTS.md and README, so that Discovery can end in a Repository list.
60. As an agent, I want a `domains/<domain>.md` page per Domain, so that I can start from a business area.
61. As a tool author, I want a `map.json` with the same data, so that a future CLI or MCP server can read it.
62. As a developer, I want every fact in the Map tagged Extracted or Inferred, so that agents know what to trust.
63. As a developer, I want the Map written into one folder per Workspace inside a Map repository per owner, so that personal and work Maps never mix.
64. As a developer, I want a CI workflow template that scans nightly and on manual dispatch and commits the Map directly, so that the Map stays current without pull requests.

### Agent access and Playbooks

65. As a developer, I want `atlas install` to write the `atlas` skill and the `/atlas-enrich` command into each harness's global skills folder it finds, so that every agent I use can read the Map.
66. As a developer, I want the skill configured with the Map repository URL and to pull it into `~/.atlas/<workspace>/` before each Job, so that agents always read the latest Map.
67. As a developer, I want nothing added to my product Repositories by the install, so that Atlas stays out of their history.
68. As an agent, I want a Discovery Playbook that goes from a work description through the Map index and Unit profiles to the Units, Components and Repositories involved, so that I can answer "which Repositories does this touch?".
69. As an agent, I want an Impact analysis Playbook that lists direct users, indirect users up to two hops (marked indirect) and Pins, so that I know what a change can break.
70. As an agent, I want users of a Client library counted as direct users of the API it wraps, marked "via <client> <version>", so that service API changes aren't underestimated.
71. As an agent, I want a Scope definition Playbook that produces a Scope brief with five sections (Units and Components touched, Interfaces changed or added with their users, Entry points, Repositories involved, Unknowns), so that scope is consistent and comparable.
72. As an agent, I want the Unknowns section to list Unresolved uses, Stale unit profiles and Inferred facts the brief relies on, so that risks are explicit.

### Benchmark

73. As a developer, I want a benchmark built from past Requirements and the Repositories and Components they actually touched, so that I can measure Discovery quality.
74. As a developer, I want the benchmark to score what Discovery finds and what it wrongly adds, so that both misses and noise are visible.
75. As a developer, I want the Requirement being scored hidden from Requirement history during scoring, so that Discovery can't look the answer up.
76. As a developer, I want the benchmark runnable against my reference Workspace, so that I can tell whether a change to Extractors, matching or Unit profiles helps.

## Implementation Decisions

- **Runtime and packaging**: Go, shipped as one static binary built with `go build`. Source parsing uses tree-sitter (go-tree-sitter). Identifiers (Unit key, Component key, Interface identifiers, Requirement IDs) are distinct defined types (`type UnitKey string`) with validating `From`/`Of` constructors. Ports and adapters throughout. Structured logs for scans.
- **Modules**:
  - *Workspace config*: loads and validates `workspace.yaml` (Repositories by remote URL, Internal prefixes and git orgs, Requirement ID pattern, Enrichment provider, Convention rules, per-ecosystem opt-in to running tools) and resolves Repositories under `--root`.
  - *Repository reader*: the only module that touches git and the filesystem; gives Extractors a read-only view of a Repository's default-branch files plus commit metadata. Never reads `.env` files or secret objects.
  - *Extractor port*: the contract every Extractor implements. An Extractor declares its stage (Structure, Surface or Deployment), receives the Repository view plus earlier-stage facts, and returns facts (Units, Components, Interfaces provided or used, Pins, Entry points, Deployments, External libraries and systems), each tagged Extracted or Inferred with its source location. Extractors never run builds unless the Workspace opts in for that ecosystem.
  - *v1 Extractors*: Cargo (workspaces, path and git dependencies), Go modules, npm (Node and Bun workspaces), Flutter/pub, Tauri (bundled frontend → Bundles), Dockerfile (Service unit signal; shallow Deployment), OpenAPI (provided and used HTTP Interfaces).
  - *Convention rules*: a built-in Extractor driven by `workspace.yaml` rules (file glob plus field mapping) for house conventions such as pinned contracts.
  - *Descriptor reader*: reads `.atlas.yaml` (and Backstage `catalog-info.yaml` where present) and produces Descriptor facts with top precedence.
  - *Merge and link core*: merges facts by Unit and Component key with precedence Descriptor → Extracted → Inferred, flags conflicts, classifies dependencies as Internal or External, matches used Interfaces to providers (contracts first, then config heuristics, else Unresolved use), derives Relationships (Depends on, Calls, Publishes / Consumes, Shares data store, Bundles), and records aliases for moved keys.
  - *Requirement history*: reads Requirement IDs from merged pull requests when GitHub access is available, otherwise from default-branch commit messages, and attaches them to Units and Components by changed paths, recording the source.
  - *Unit profile store*: persistent Unit profiles in the Map repository, keyed by Unit key, with staleness computed from changes under the Unit's path that altered its Extracted facts. A single Unit profile schema validates every write and rejects content that looks like a secret.
  - *Enrichment*: API mode (headless, provider from `workspace.yaml`) and Agent mode via `atlas enrich pending` (JSON list of Units needing a Unit profile, with the context the agent needs) and `atlas enrich apply <unit>` (Unit profile JSON on stdin). Grounds Concepts in Knowledge repositories' vocabulary.
  - *Map writer*: writes `INDEX.md`, `units/`, `repositories/`, `domains/` and `map.json` into the Workspace's folder, tagging every fact and stamping Repository and commit SHA. Deterministic output order, so unchanged facts produce no diff.
  - *Installer*: `atlas install` writes the `atlas` skill (Discovery, Impact analysis, Scope definition Playbooks) and the `/atlas-enrich` command into each detected harness's global skills folder with the Map repository URL; the skill pulls the Map into `~/.atlas/<workspace>/` before each Job.
  - *Benchmark*: builds cases from past Requirements and the Repositories and Components they touched, runs Discovery with the scored Requirement hidden from Requirement history, and reports what was found and what was wrongly added.
  - *CI workflow template*: nightly plus manual dispatch; scans default branches, runs API-mode Enrichment if a key is configured, commits the Map directly.
- **CLI surface in v1**: `atlas scan`, `atlas enrich pending`, `atlas enrich apply`, `atlas install`, and the benchmark command. No query CLI and no MCP server; a future MCP server wraps the CLI.
- **Map contract**: `map.json` is the canonical data; the Markdown pages are rendered from the same model. Every fact carries: kind, value, Extracted or Inferred, source Repository, commit SHA, and the Extractor or Descriptor that produced it.
- **Precedence and safety**: Descriptor wins over Extracted, Extracted over Inferred; conflicts are flagged. Names only, never values. Atlas never scans outside the Workspace.

## Testing Decisions

- **What a good test is**: it exercises external behaviour only, through one of the two seams below, and asserts on observable output (the facts an Extractor returns, or the Map files and CLI output). No test reaches into module internals, private helpers or intermediate data structures; refactoring inside a seam must not break tests.
- **Seam 1: the Extractor port.** Each Extractor is tested directly against small file-tree fixtures (no git needed), asserting the facts it returns for its stage, including Extracted versus Inferred tagging and source locations. Covers Cargo, Go modules, npm, pub, Tauri, Dockerfile, OpenAPI and Convention rules, plus the Descriptor reader. This is where ecosystem edge cases live (workspaces, git dependencies with tags, path dependencies, bundled frontends).
- **Seam 2: the `atlas` CLI on fixture Workspaces.** Each fixture is a temporary folder of small git repositories with real commits and manifests. Tests run `atlas scan --root <fixture>` and assert on `map.json` and the Markdown pages: Units, Components, keys and aliases, Interfaces, Pins, Relationships (including Bundles and see-through Client libraries), Unresolved uses, Internal versus External, the names-only rule, SHA stamps, deterministic output, and Requirement history from commit messages. Enrichment tests run `atlas enrich pending` and `atlas enrich apply` with JSON on stdin and assert on what is kept, rejected (bad schema, secret-like content) and marked stale after a second scan. `atlas install` is tested against a fake home folder, asserting which files are written where. The benchmark is tested on a fixture with Requirement IDs in its commits, asserting that the scored Requirement is hidden.
- **Prior art**: none yet; this is the first code in the repository. These two seams set the pattern for every later Extractor (JVM, Kubernetes, Terraform, Python).
- **Not tested automatically in v1**: API-mode Enrichment against a live provider, reading pull requests from GitHub, and the quality of Playbook output in a real harness. The benchmark run on the reference Workspace is the check for Discovery quality.

## Out of Scope

- v2 and later Extractors: Maven, Gradle (including Kotlin DSL), proto/gRPC, Kubernetes (manifests, Kustomize, Helm), Terraform, Python, C++, Bazel.
- Running ecosystem build tools during scans (the opt-in exists in config but no v1 Extractor uses it).
- Deep infrastructure modelling: replicas, resources, IAM, networking, module internals, templating, per-environment differences (ADR-0004).
- A query CLI and an MCP server.
- Symbol-level analysis inside Repositories (agents use codegraph, LSP or grep).
- Scanning feature branches or per-push triggers.
- Rebuilding the Map as of before each Requirement for the benchmark.
- Runtime-loaded Extractor plugins.
- Cross-Workspace links (a library shared across products).

## Further Notes

- The design record is `docs/design.md`, `GLOSSARY.md` and ADRs 0001–0004 in this repository; this spec must not contradict them.
- The personal reference Workspace for manual checks and the benchmark is a product of six Repositories with a modular-monolith Rust API, Next.js web, Tauri desktop bundling the web export, Flutter mobile with embedded Rust, a Rust library consumed by git tag at different versions, a Rust geo service with a published OpenAPI contract, and a Knowledge repository holding the PRD, product glossary and ADRs.
- Measured on that Workspace: commits citing a Requirement are 1–21% per Repository; 65 Requirements touch a code Repository but only 6 touch two or more. Pull request descriptions carry the IDs reliably, which is why Requirement history prefers them.
- Unknowns: where the reference Workspace deploys; the exact skill folder Codex reads (Devin Desktop's docs list `~/.config/devin/skills/`, `.devin/skills/` and `.agents/skills/`); the work scenario has not been tested against real Repositories.
