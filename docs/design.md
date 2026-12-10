# Atlas design decisions

The decisions agreed while designing Atlas, in one place. Terms are defined in [GLOSSARY.md](../GLOSSARY.md); the hard-to-reverse choices have ADRs in [docs/adr](adr/). Items marked **Open** are not decided yet.

## 1. Purpose and scenarios

Atlas maps a Workspace of git Repositories into a Map that AI agents (Claude Code, Codex, Devin Desktop) read to speed up three Jobs: Discovery, Impact analysis and Scope definition.

It must serve two scenarios:

- **Personal products**: a handful of Repositories per product, typically a front end, a mobile app and one back end (Go, Rust or TypeScript on Node/Bun). The most complex has a modular-monolith back end with one bounded context per crate, web and desktop front ends, a mobile app, a shared library consumed by git tag, and a Knowledge repository holding the PRD, product glossary and ADRs. That product is the reference Workspace for testing.
- **Work**: mainly Java/Kotlin, with Python expected. A feature usually spans client-library, common-library, service and Kubernetes configuration Repositories. This calls for breadth across many Repositories.

So Atlas goes one level deep (Components inside Units) and wide (many Repositories).

## 2. Build, not adopt

Atlas is its own tool (ADR-0001). GitNexus is a design reference only (noncommercial license). For symbol-level detail inside a Repository, agents use that Repository's own tooling (codegraph, LSP, grep).

## 3. Model and identity

- The Map is made of Units (Service, Library, Tool, App), optional Components inside them, Interfaces Units provide or use, Relationships derived from those, Entry points, Deployments, Domains, Unit profiles and Requirement history.
- **Unit key**: the Repository's remote name plus the path inside it (`acme/platform/libs/billing-client`). Never a local folder path. A moved Unit keeps its old key as an alias.
- **Display name**: from the Descriptor, else the package, chart or artifact name. Need not be unique.
- **Component key**: the Unit key plus the Component's path inside the Unit, with an alias when it moves.
- A client library is its own Library unit. A Repository's role follows from what it holds; there is no repository-type field.
- Domains attach to Components, or to whole Units without Components. A Unit can span Domains.

## 4. Detecting Units and Components

- Deterministic heuristics first: Dockerfile or long-running entrypoint → Service unit; published package manifest → Library unit; `bin`/CLI entry → Tool unit; front-end framework → App unit. Components come from workspace members (Cargo workspaces, npm workspaces and the like).
- Extractors never see `spikes/`, `examples/` or `fixtures/` folders (any path segment), and `workspace.yaml` `exclude:` lists more Repository-relative paths or globs to skip; a Descriptor can still state a Unit anywhere.
- A Descriptor (`.atlas.yaml` at a Repository's root, listing its Units and Components by path) overrides or completes the heuristics. Backstage `catalog-info.yaml` is read as the Descriptor where it exists.
- Owning team: from the Descriptor, then `CODEOWNERS`; otherwise blank, never guessed.

## 5. Interfaces and relationships

- Matching order: contract files first (OpenAPI, proto, AsyncAPI, package names, pinned contracts) → Extracted; then configuration heuristics (base URLs, env var names, topic strings, connection names) → Inferred; anything left is an Unresolved use, listed rather than guessed.
- **Internal** means provided inside the Workspace, recognised by an internal name prefix or an internal git organisation, both set in `workspace.yaml`. A dependency that looks Internal but has no provider is an Unresolved use.
- **Pins**: the version a user fixes of a Library unit's package or an Interface's published contract. House pin conventions (for example a `contract.pin.json` plus `<name>-contract-v*` release tags) are declared as Convention rules.
- **Bundles**: one Unit packages another's build output (for example a desktop shell bundling a web export). When a Flutter App unit's native-assets `hook/build.dart` uses `native_toolchain_rust` and names an in-Repository `Cargo.toml`, the App unit Bundles that Cargo Library unit: it packages the crate's compiled output rather than consuming a published package, so this is not a Depends on Relationship.
- **External libraries**: name and Pin only, never scanned or traversed. **External systems**: name only, no Unit profile, linked to the Units that use them (`externalSystems` in `map.json`, a section of `INDEX.md`). A Library unit whose Calls reach a Unit's HTTP API is recorded as wrapping it (`wraps` / `wrappedBy`). Publishes / Consumes (Topics) and Shares data store are Inferred from Deployment config (compose `depends_on` to broker and data-store images) and broker env var names; the publish-versus-consume direction is not inferred. Entry points come from manifests (Cargo bin targets, Go `cmd/*/main.go`, npm `bin`/`main`/`start`, Dockerfile ENTRYPOINT/CMD executable, Dart/Flutter `main`).
- Atlas never scans or traverses anything outside the Workspace.

## 6. Extractors

See ADR-0004. Extractors sit behind one port in three stages (Structure, Surface, Deployment), merged by Unit key with precedence Descriptor → Extracted → Inferred, conflicts flagged. They read files and never run builds unless opted in per ecosystem. Deployment is shallow: tool name, which Units it deploys, names linking Units, names of shared Topics and data stores; nothing else.

Ecosystem order:

- **v1 (personal)**: Cargo (workspaces and git dependencies), Go modules, npm (Node and Bun), Flutter/pub, Tauri, Dockerfiles, OpenAPI.
- **v2 (work)**: Maven, Gradle (including Kotlin DSL), proto/gRPC, Kubernetes (manifests, Kustomize, Helm), Terraform.
- **v3**: Python (pyproject).
- Later as needed: C++ (CMake, Conan, vcpkg), Bazel and others. The port must allow several Extractors per Unit and one Extractor reporting several languages.

## 7. Enrichment and Unit profiles

- A Unit profile holds purpose, Capabilities, Concepts, owning team and stack, with a short section per Component. Concepts use the Workspace's own vocabulary, read from its Knowledge repositories; Domains come from their product areas when present. Product areas are the direct child folders of `docs/product/areas/`; Atlas infers a Domain attachment when a lowercase alphanumeric product-area token appears in a Component path or display name (or, for a Unit without Components, in the Unit path, display name or root Repository name). These matches are Inferred, and a Domain stated by a Descriptor or Extractor at the same level suppresses them. A Repository is a Knowledge repository when its Descriptor says `knowledge: true` or `workspace.yaml` lists its remote under `knowledge:` (each must also be under `repositories`), so product Repositories need no Atlas file.
- Two modes, one format (ADR-0003): API mode (headless, API key, provider set in `workspace.yaml`) and Agent mode (`/atlas-enrich` in the user's harness, via `atlas enrich pending` and `atlas enrich apply`). Atlas validates every Unit profile against one schema.
- Unit profiles persist across scans; a scan carries them forward and marks them stale. Only stale and missing ones are rewritten. A Descriptor always wins.
- **Staleness**: a Unit profile goes stale when files under its Unit's path change and its Extracted facts change (a new Component, Interface, Entry point or dependency). Edits that leave Extracted facts alone don't count. A glossary change does not stale Unit profiles by itself (it would stale every profile after every glossary edit); to rewrite them, run `atlas enrich pending|run --all` or `--unit <key>`, which also pick profiles that are neither missing nor stale. Descriptor-stated profiles are never selected.
- Names only, never values: no credentials, tokens or connection strings, no `.env` files, no Kubernetes Secret objects. `enrich apply` rejects a Unit profile that looks like it contains a secret.

## 8. Requirement history

- Requirement IDs (matching an ID pattern set in `workspace.yaml`) are attached to the Units and Components whose files the citing change touched.
- Source: merged pull request titles and descriptions, mapped to the files their merge commit changed, when GitHub access is available (the `gh` CLI signed in locally, or a token in CI), unioned with git commit messages (subject and body) on default branches, which are always read so IDs cited only by direct pushes are not lost. When GitHub access is unavailable a Repository falls back to commit messages only and the Map says the history is partial. Each entry records which source it came from — `commit`, `pull_request`, or `mixed` when both cite it — and the history-level source is `mixed` when both kinds of citation appear.
- Why both: measured on the reference Workspace (valid PRD IDs only, default branches), commits citing a Requirement are about 1–21% per Repository; 65 Requirements touch at least one code Repository, but only 6 touch two or more. CI enforces IDs on pull request descriptions, not commits.

## 9. The Map

- A Workspace has one Map. Its Map home is either one folder in a Map repository (personal and work never mixed) or an in-Repository folder such as `.atlas/`; either way `workspace.yaml` lists Repositories by remote URL. `atlas init --root <dir>` generates that file from the clones directly under `--root`: it reads each `origin`, reports skipped folders, infers a strict-majority internal git organisation, marks likely Knowledge repositories for review, and refuses to overwrite an existing file without `--force` (printing the proposed diff). The default Workspace folder is `~/.atlas/<name>/<name>`; scan takes `--name` or derives `<name>` from the `--root` folder, while `--workspace` can still point anywhere. Local runs take `--root <dir>` and look for a folder named after each Repository; missing ones are reported.
- The Workspace folder may live inside one of the scanned Repositories — `.atlas/` at that Repository's root is the usual in-Repository Map home. In that case `atlas scan --workspace <repo>/.atlas` needs no `--root`: Atlas derives the host Repository from its containing git work tree, requires its `origin` to be the same remote listed in `workspace.yaml` (SSH and HTTPS spellings of one remote both count), and uses the host's parent folder as the root so multi-repo Workspaces still find their sibling clones. A host with no origin is refused because Unit keys need the remote name.
- The Map's folder is treated like an `exclude:` path in the Repository that hosts it: Extractors never see it, a Repository's recorded SHA is the newest commit that changed a mapped path, commits that only write the Map never move it or cite Requirements, and those commits never stale a Unit profile — including a Unit at the Repository root.
- Layout per Workspace folder:
  - `INDEX.md`: the Map index, one line per Unit (name, kind, Domain, Repository, Capabilities) with its Components inline. The Domain column rolls up the Unit's direct Domains and its Components' Domains; `map.json` keeps the exact attachment level.
  - `units/<unit>.md`: frontmatter, Unit profile, Interfaces provided and used, Relationships, Entry points, Deployment, and one section per Component (Entry points, Interfaces, Domain, Requirement history).
  - `repositories/<name>.md`: Units held, default branch, last scanned SHA, owners, Deployments held for Units elsewhere; links to the Repository's own AGENTS.md/README rather than copying them.
  - `domains/<domain>.md`: each Domain and its Components and Units.
  - `map.json`: the same data, machine-readable.
  - `.atlas-scan`: local-only Maps only (no git remote), a constant-content marker whose file modification time is the last scan time. Remote-backed Maps use commit freshness instead, so CI does not gain the marker.
  - `.atlas-scan-root`: local-only Maps only, the absolute `--root` of the last scan, read by `atlas doctor` to verify Repository clones.
- Every fact is tagged Extracted or Inferred and stamped with the Repository and commit SHA it came from.
- Built by a nightly scheduled CI job (plus manual dispatch) scanning default branches only. Scans and Agent-mode runs commit directly to the Map repository's default branch; corrections go through Descriptors, never by editing the Map. A solo user can keep the same plain-file Map local-only: no remote or CI refresh. `/atlas-enrich` in that mode leaves commit and push out, while `atlas scan --commit` can still record refreshes in local git history.
- For a dedicated Map home, `atlas map init` creates the Map repository: the Workspace folder becomes a git repository with its contents committed. `--local` is a supported end state — no sharing, no CI refresh, no other machines — that still keeps every refresh reviewable through `atlas scan --commit`; `atlas map init --remote <url>` later pushes the existing history and updates the installed skills' config. Publishing (`--remote`, or `--github <owner>/<name>` which creates a private repository through `gh`) never happens without an explicit yes, because the Map names Repositories and Units and may be private.
- `atlas setup <root>` chains init, scan, map init and install with confirmed defaults. When `<root>` is inside one git work tree (and is not itself a folder holding clones, such as `~/code` under a dotfiles home Repository), setup uses the in-Repository Map home `<top>/.atlas` instead: it runs the mono-repo init flow, scans with the in-Repository root inference and installs the Workspace-agnostic skill; there is no Map repository and nothing to publish because the Map is versioned and shared with the Repository itself, so `--map`/`--local` are refused and setup never commits into the product Repository. A folder of sibling clones keeps the dedicated-Map flow. Re-running either converges on the same result.

## 10. How agents use it

- `atlas install` writes the `atlas` skill (three Playbooks) and the `/atlas-enrich` command into each harness's global skills folder it finds (`--harness claude|codex|devin` limits which). `--workspace` is either a name (the shared `~/.atlas/<name>/<name>` default) or an absolute/`~` path elsewhere, and that exact Workspace folder is written into the skill's config. With `--map`, the config also carries the Map repository URL and the skill clones or pulls the Workspace folder itself — the git root of a dedicated Map repository — before each Job; without `--map`, the skill reads the local-only Map in place, reports `.atlas-scan` freshness, and `/atlas-enrich` skips commit and push. Remote `--map` URLs are validated with time-boxed `git ls-remote` before any config is written. Nothing is added to product Repositories.
- `atlas install --map <git-url|dir> [--path <folder>]` (no `--workspace`) registers a Workspace in `~/.atlas/workspaces.yaml`: its name (from `--path`, else the home's name), the Map home, the `--path` (default `.`: the Workspace folder is the repository root of a dedicated Map; `--path` is for homes that hold several Workspace folders, or an in-Repository Map such as `.atlas`) and the Repository remotes read from the Map's `workspace.yaml`. A URL home is cloned or pulled into `~/.atlas/<name>/`; a local folder is read in place. It also installs the Workspace-agnostic skill, which, with no local `.atlas/`, matches the current Repository's `origin` against that list (several matches: ask which; none: say so and stop).
- `atlas doctor` validates Map URLs written into harness config and checks Map homes against the remote, not only local caches: the URL must resolve and a shallow time-boxed clone must contain the configured Workspace path. For a Workspace-specific dedicated Map that path is the repository root; for a registered home it is the entry's `path` (`.` by default, or `--path` such as `.atlas`). When an in-Repository Map lets Atlas infer the scan root, doctor checks that every Repository in `workspace.yaml` is cloned there with the matching origin; when no root can be determined (a local-only scan records its `--root` in `.atlas-scan-root`; remote-backed Maps do not, since the path is machine-local), doctor emits an explicit non-blocking warning instead of passing that check.
- **Discovery**: read the Map index, pick candidate Units and Components, open their Unit profiles; end with the Repositories involved.
- **Impact analysis**: direct users, plus indirect users up to two hops marked as such, plus Pins. Client libraries are see-through: their users count as direct users of the API they wrap ("via `orders-client` 2.3").
- **Scope definition**: produces a Scope brief with five sections: Units and Components touched (modify, extend or new), Interfaces changed or added with their users, Entry points to start from, Repositories involved, and Unknowns (Unresolved uses, Stale unit profiles, Inferred facts relied on).

## 11. Benchmark

- Built from past Requirements and the Repositories and Components they actually touched. Discovery is run from the Requirement's description and scored on what it finds and what it wrongly adds.
- The Requirement being scored is hidden from Requirement history, and `benchmark hide` can also hide whole ID prefixes so neighbouring Requirements in the same area don't leak the answer. `benchmark sample` lists a deterministic sample of case IDs without the ground truth, keeping the case list out of the agent's view; `benchmark cases`, `hide` and `score` are operator-side commands that do see the ground truth. Unit profiles written after the change still leak a little, so scores are slightly optimistic; rebuilding the Map as of before each Requirement is deferred.

## 12. v1 scope

`atlas init`, `atlas scan` (with `--commit` to record the refresh in the Map repository), `atlas map init`, `atlas enrich pending|apply`, `atlas install`, the `atlas` skill with three Playbooks, the `/atlas-enrich` command, a CI workflow template, and the benchmark. No query CLI and no MCP server; an MCP server, if added, wraps the CLI.

## 13. Implementation

Go, shipped as one static binary (`go build`), tree-sitter (go-tree-sitter, per ADR-0005; not used yet) as the planned source parser, distinct defined types with validating constructors for identifiers, ports and adapters with one adapter per Extractor.

## 14. Unknowns

- Where the reference Workspace deploys (no deploy workflow found); its Deployments stay unknown.
- The skill folder each harness reads: Devin Desktop's docs list `~/.config/devin/skills/`, `.devin/skills/` and `.agents/skills/`; Codex reads personal skills from `~/.agents/skills/` (`~/.codex/skills/` is the deprecated legacy path, still read for backwards compatibility).
- The work scenario has not been tested against real Repositories.
