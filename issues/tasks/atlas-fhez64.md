---
title: Entry points from contract files, with source and Requirement links
status: done
key: ATLAS-94
resolution: completed
type: epic
priority: medium
links:
- type: adr
  target:
    system: file
    id: atlas/docs/adr/0013-entry-points-from-contract-files-with-links-written-into-the-map.md
repository: atlas
reporter: rodrigomendes
source_key: bedrock:entry-points-links:spec
created_at: 2026-12-13T14:46:37.969403Z
updated_at: 2026-12-13T22:09:01.791370Z
resolved_at: 2026-12-13T22:09:01.791370Z
---

## Problem Statement

People and agents who read the Map can see that a Unit provides an HTTP API, but not what the API offers. A Service unit with an OpenAPI file shows one Interface and nothing below it. gRPC and GraphQL APIs do not appear at all. CLI subcommands appear only as the binary that holds them. To learn which operations a Unit exposes, a reader opens the Repository and searches it.

Requirement history has the same gap. A Requirement is a bare ID such as `PAY-123`. Nothing in the Map or the Map view leads to the ticket it names, or to the code behind it.

## Solution

Atlas reads API contract files (OpenAPI, `.proto`, GraphQL schema) and lists one Entry point for each operation, under the Interface the contract defines. Each Entry point carries its file, its line and a permalink to that line at the scanned SHA. CLI subcommands, which only code holds, are stated in the Descriptor. Requirements link to their tracker item through one URL template in `workspace.yaml`, and they show the title of the first pull request that cites them as a hint. The scan writes all links into the Map, so agents and the Map view read the same links. The Map view shows Entry points grouped under their Interfaces and opens every link in a new tab. Enrichment never sees a link.

## User Stories

### US-01 REST operations from an OpenAPI file

**As an** **agent**, **I want** each operation of an OpenAPI file in a *Unit* listed as an *Entry point* under that file's HTTP *Interface*, **so that** I can find the exact operation a change touches without opening the *Repository*.

An operation is one method plus path, named like `GET /orders/{id}`. A contract file in a skipped path is not read, as today.

### US-02 gRPC methods from a proto file

**As an** **agent**, **I want** each method of each service in a `.proto` file in a *Unit* listed as an *Entry point* under a gRPC *Interface*, **so that** gRPC APIs appear in the *Map* like HTTP ones.

Named `<package>.<Service>/<Method>`, such as `orders.v1.OrderService/CreateOrder`. A `.proto` file with no service defines no *Interface*.

### US-03 GraphQL root fields from a schema file

**As an** **agent**, **I want** each field of the Query, Mutation and Subscription types in a GraphQL schema file listed as an *Entry point* under a GraphQL *Interface*, **so that** GraphQL APIs appear in the *Map*.

Named `Query.order`, `Mutation.createOrder`. Fields added with `extend type Query` count too.

### US-04 Entry point file and line

**As an** **agent**, **I want** every contract *Entry point* to record its file and the line where it is declared, **so that** I can open it at that line.

### US-05 Permalink at the scanned SHA

**As a** **developer**, **I want** every *Entry point* to carry a link to its file and line at the SHA the *Map* was scanned at, **so that** the line I land on is the one the *Map* describes.

An *Entry point* with no line links to the whole file.

### US-06 Link host derived from the remote

**As a** **Workspace maintainer**, **I want** link URLs derived from each *Repository*'s remote with no configuration, **so that** links work on GitHub, GitLab and Bitbucket out of the box.

A *Repository* on any other host, or with no remote, gets no links. Its *Entry points* are still listed.

### US-07 Remote credentials never leak

**As a** **Workspace maintainer**, **I want** user names, tokens and passwords in a remote URL left out of every link, **so that** the *Map* never publishes credentials.

### US-08 CLI subcommands from the Descriptor

**As a** **Workspace maintainer**, **I want** to list a *Unit*'s CLI subcommands as `entry_points` (name, path and optional line) in its *Descriptor*, **so that** commands that only code holds appear in the *Map* as command *Entry points*.

These *Entry points* belong to no *Interface*. A *Descriptor* *Entry point* gets a link like any other.

### US-09 Client copies of a contract

**As a** **Workspace maintainer**, **I want** to list a contract file under `uses` in a *Unit*'s *Descriptor*, **so that** the *Unit* uses that *Interface* instead of providing it.

Without that entry, a *Unit* provides every contract file under its path. A used contract adds no *Entry points* to the *Unit*.

### US-10 Entry points belong to their Component

**As an** **agent**, **I want** a contract *Entry point* to belong to the *Component* whose path holds its contract file, **so that** *Scope definition* can name the *Component* to start from.

### US-11 Requirement links to its tracker item

**As a** **developer**, **I want** each *Requirement* in *Requirement history* to link to its tracker item through the `requirements.url` template in `workspace.yaml`, **so that** I can open the ticket behind a change.

The template holds one `{id}` placeholder. The ID is URL-escaped before it is inserted.

### US-12 Requirement with no template

**As a** **developer**, **I want** a *Requirement* shown as its plain ID when `requirements.url` is not set, **so that** a *Workspace* with no tracker still works as today.

### US-13 Requirement hint from its pull request

**As a** **developer**, **I want** each *Requirement* row to show the title of the first pull request that cites it, **so that** I can tell *Requirements* apart without opening each one.

A *Requirement* cited only by commits shows no hint. Atlas never fetches the tracker item.

### US-14 Entry points in the Unit markdown

**As an** **agent**, **I want** the *Unit* markdown to list every *Entry point*, one line each, grouped under its *Interface*, with its link, **so that** I read operations and links without parsing `map.json`.

No cap: an *Interface* with 300 operations lists 300 lines. Command *Entry points* sit in their own group.

### US-15 Entry points in the Map view

**As a** **developer**, **I want** the *Map view* detail pane to show *Entry points* grouped under their *Interface*, each opening its link in a new tab, **so that** I can go from a *Unit* to its code in one click.

Long groups start collapsed. An *Entry point* with no link shows as plain text.

### US-16 Requirements in the Map view

**As a** **developer**, **I want** each *Requirement* in the *Map view* to open its tracker item in a new tab and show its pull request hint, **so that** *Requirement history* is navigable.

### US-17 Enrichment never sees links

**As a** **Workspace maintainer**, **I want** *Enrichment* input to carry each *Entry point*'s kind and name but no link or line, **so that** prompts stay small and the model gets no URLs.

This covers both `atlas enrich pending` and `atlas enrich run`.

### US-18 Links never make a Unit profile stale

**As a** **Workspace maintainer**, **I want** a new SHA, a changed line or a changed link template to leave every *Unit profile* fresh, **so that** links cost no *Enrichment*.

### US-19 One-time stale unit profiles after the upgrade

**As a** **Workspace maintainer**, **I want** each *Unit* that gains contract *Entry points* on the first scan after the upgrade to get a *Stale unit profile*, **so that** its next *Unit profile* is written with its operations in view.

## Implementation Decisions

Single repo (atlas). Decisions recorded in ADR 0013, building on ADR 0003 (profile staleness), ADR 0004 (Extractor port) and ADR 0011 (no prose).

- **Domain.** Interface kinds gain `gRPC` and `GraphQL`. A fact's source gains an optional line. An Entry point gains an optional reference to its Interface (kind and name) and an optional URL. Contract operations use one new Entry point kind, `operation`; the protocol comes from the Interface kind. A Requirement entry gains an optional URL and an optional hint (the first citing pull request's title). A Repository in the Map gains an optional web base.
- **OpenAPI Extractor.** Keeps the HTTP Interface it emits today and adds one Entry point per operation, with its line.
- **New gRPC and GraphQL Extractors.** Behind the existing Extractor port. Each emits one Interface per contract file that defines services or root types, plus one Entry point per method or root field. They read identifiers only, never descriptions, summaries or comments (ADR 0011).
- **Descriptor.** Each unit gains `entry_points` (list of name, path, optional line; kind `command`) and `uses` (list of contract paths). A used contract becomes a use of that Interface, not a provided one, and gives no Entry points.
- **Configuration.** `requirements.url`: an http(s) template with exactly one `{id}`, validated at load. No other new key.
- **Link building, during scan.** The web base comes from the remote: `github.com`, `gitlab.com` and `bitbucket.org`, in SSH and HTTPS forms, with user info removed. File links use each host's blob shape at the scanned SHA, with the host's line anchor. Paths are URL-escaped. Unknown host or no remote gives no URL. Requirement URLs come from the template. The hint comes from pull request data scan already reads.
- **Map writer.** `map.json` carries the new fields. The Unit markdown groups Entry points under their Interface, one line each with its link, commands in their own group. Names are written as code spans. Requirement history lines carry the link and the hint.
- **Enrichment.** The pending-Unit context drops Entry point URLs and lines, and Repository web bases. The profile fingerprint stays kind plus name, so links never cause staleness.
- **Map view.** The detail pane groups Entry points under Interfaces and renders links as anchors only for `http`/`https` URLs, with a new tab and `noopener noreferrer`. Long groups collapse. Requirement rows link to the tracker and show the hint. The dead read of a Requirement title goes away. The drawer is designed with the ui-ux-pro-max skill.

## Testing Decisions

- A good test drives Atlas from the outside and checks what a reader sees: `map.json`, the Unit markdown, and `atlas enrich pending` output. It never checks internal structs.
- **Primary seam: `atlas scan` through the CLI entry used by the existing scan tests**, with git Repositories built by the test file-tree helper and given remotes. It covers US-01 to US-14 and US-17 to US-19: Entry points per contract, links per host, no-link hosts, stripped credentials, Descriptor `entry_points` and `uses`, Requirement URLs and hints, markdown grouping, and fresh or stale profiles across two scans. It misses parsing corner cases that are costly to stage, and the Map view.
- **Secondary seam: each contract Extractor's Extract**, with prior art in the OpenAPI Extractor tests. It covers line numbers, `$ref` paths, several services in one `.proto`, `extend type Query`, files with no services, and malformed files. It misses cross-Repository behaviour.
- **Third seam: the Map view in headless Chrome**, driven by chromedp from a Go test. The test serves the view from a committed synthetic Map with Teramigo's shape: a Rust modular-monolith API whose OpenAPI operations span several Components, a geo Service unit with an OpenAPI JSON file, Tauri, Flutter and web App units, a git-tagged Library unit, a knowledge Repository, Requirements with and without hints, and one Repository on an unknown host. All names are neutral, because atlas is public and Teramigo is private. It covers US-15 and US-16: grouping, collapse, anchor attributes, text escaping, and no anchor without a URL. It skips when no Chrome is installed, so it misses styling and real-data volume.
- Prior art: the scan tests for Map home and commits (two scans, staleness), the setup tests for the Requirement pattern (config validation), and the Descriptor tests.

## Threat Model

- **Assets:** the Map (committed and shared), the Map view page in the user's browser, Enrichment prompts, and credentials that can appear in remote URLs.
- **Actors and trust boundaries:** contract files and Descriptors come from Repositories, and anyone who can push writes them, so they are untrusted input. `workspace.yaml` is written by the Workspace maintainer and is semi-trusted. Remotes come from local git config and can carry tokens.
- **Abuse: script injection through operation or command names in the Map view.** Mitigation: names render as text, never as HTML, and the drawer escapes them as it does every other name.
- **Abuse: `javascript:` or other scheme URLs through the template or a crafted path.** Mitigation: the template must be http(s), checked at load. Atlas builds file URLs only from a known host and escapes the path. The view renders an anchor only for an http(s) URL.
- **Abuse: credential leak through remote URLs** such as `https://user:token@github.com/...`. Mitigation: user info is removed before the web base is stored. A test asserts no credential reaches `map.json` or the markdown.
- **Abuse: reverse tabnabbing from links.** Mitigation: `noopener noreferrer` on every external anchor.
- **Abuse: markdown or link injection into the Unit markdown that agents read.** Mitigation: names are written as code spans, and only Atlas-built URLs appear as links.
- **Abuse: prompt injection through contract text in Enrichment.** Mitigation: Atlas reads identifiers only, never descriptions or summaries, and Enrichment gets no URLs.
- **Abuse: huge or malformed contract files slowing or breaking a scan.** Mitigation: a file that fails to parse is skipped with a warning naming it. The scan goes on.

## Non-functional Requirements

- **Performance:** contract parsing is linear in file size. Scan time on a Workspace with no contract files does not change. The Map grows by about one line and one URL per operation; this is accepted.
- **Consistency and idempotency:** the same SHAs and configuration give a byte-identical Map. Entry points are ordered by Interface, then file, then line.
- **Observability:** the scan summary counts Entry points by Interface kind, and names Repositories whose host gives no links.
- **Privacy:** no credential from a remote reaches the Map. The tracker is never contacted.
- **Migration and rollback:** all new fields are optional. A Map written before this change reads without error. An older Atlas reading a new `map.json` ignores the fields it does not know. Each Unit with a contract file gets a Stale unit profile once (accepted, ADR 0013).
- **Compatibility:** existing Descriptors and `workspace.yaml` files stay valid. HTTP Interfaces from OpenAPI keep their names and kinds, so existing Relationships do not change.
- **Availability:** not applicable. Atlas is a local CLI, and a missing link host or template degrades to plain text.

## Acceptance Criteria

- [ ] Scanning a Repository whose Unit holds an OpenAPI file with 3 operations gives that Unit 3 `operation` Entry points under its HTTP Interface in `map.json`, each with file, line and URL.
- [ ] A `.proto` file with 2 services and 3 methods in all gives 3 Entry points under gRPC Interfaces. A `.proto` file with only messages gives none.
- [ ] A GraphQL schema with 2 Query fields, 1 Mutation field and 1 `extend type Query` field gives 4 Entry points under a GraphQL Interface.
- [ ] For remotes on `github.com`, `gitlab.com` and `bitbucket.org`, in SSH and HTTPS forms, each Entry point URL opens the file at the scanned SHA and anchors the recorded line in that host's syntax.
- [ ] A remote on any other host, or no remote, gives Entry points with no URL, and the scan summary names that Repository.
- [ ] With a remote of `https://user:secret@github.com/org/repo.git`, neither `secret` nor `user:` appears anywhere in the Map.
- [ ] A Descriptor `entry_points` entry appears as a command Entry point with no Interface and a URL.
- [ ] A contract file listed under a Descriptor's `uses` gives the Unit a use of that Interface, and no provided Interface or Entry points from it.
- [ ] A contract Entry point inside a Component's path belongs to that Component.
- [ ] With `requirements.url: https://tracker.example/browse/{id}`, a Requirement `PAY-1` carries the URL `https://tracker.example/browse/PAY-1` in `map.json` and in the Unit markdown.
- [ ] Without `requirements.url`, Requirements appear as plain IDs. A template that is not http(s), or has no `{id}`, fails config load with an error naming the key.
- [ ] A Requirement cited by a pull request shows that pull request's title as its hint. One cited only by commits shows none.
- [ ] The Unit markdown lists every Entry point, grouped under its Interface, one line each, with its link, and commands in their own group.
- [ ] `atlas enrich pending` output contains no Entry point URL or line, and no Repository web base.
- [ ] Rescanning after a new commit that changes only line numbers, the SHA or `requirements.url` leaves every Unit profile fresh.
- [ ] The first scan with this change marks a Unit with a contract file as having a Stale unit profile. The scan after it, with no other change, leaves it fresh once rewritten.
- [ ] In the Map view, Entry points appear grouped under their Interface, links open in a new tab with `noopener noreferrer`, an operation named `<img src=x onerror=alert(1)>` renders as text, and Requirement rows link to the tracker with their hint.
- [ ] A headless-browser test of the Map view over the committed Teramigo-shaped fixture checks Entry point grouping, link attributes, text escaping and Requirement links. It passes under `go test ./...` where Chrome is installed, and skips with a message where it is not.
- [ ] The committed fixture contains no Teramigo names, hosts, operations or Requirement IDs.
- [ ] Two scans of the same SHAs and configuration give byte-identical `map.json` files.
- [ ] `go test ./...` passes.

## Out of Scope

- Incremental scanning based on diffs since the last scanned SHA (its own grill).
- Reading CLI framework code (cobra, clap, urfave, argparse) to find subcommands, and Convention rules for commands.
- AsyncAPI and other message contracts. Topics stay as they are.
- Self-hosted Git hosts and a link-template override.
- Fetching tracker titles or any tracker content, and several Requirement patterns or trackers per Workspace.
- Linking to the default branch instead of the scanned SHA.
- Running the view test against the real Teramigo Map, or in CI where Chrome is absent.

## Further Notes

- The Entry point kind `operation` was decided while writing this spec, not in the grill. It keeps the glossary's kinds and lets the Interface kind carry the protocol.
- The Map view currently reads a Requirement title that the Map never sets. US-16 replaces it with the pull request hint.
- Code that switches on Interface kind (the Map view, the atlas skill's Playbooks, Relationship derivation) was not checked for handling the new `gRPC` and `GraphQL` kinds. The first ticket that adds them should check it.
- Use the ui-ux-pro-max skill for the Map view drawer design.
- The view test adds one Go dependency (chromedp), chosen over Playwright to keep the repo Go-only. Check whether CI images have Chrome; if not, the test skips there.
