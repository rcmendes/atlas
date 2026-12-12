---
status: accepted
---

# The Map view is served by a foreground local server

`atlas view` serves a read-only page on `127.0.0.1` while the command runs in the foreground, and stops on Ctrl-C. It opens the default browser unless `--no-open` is given. Nothing stays running after the command exits, so "0 daemons" still holds. The page shows the Relationship graph, an index of Units and a detail pane for one Unit, so a person can see how the Workspace fits together without reading `map.json`.

The view only reads. It never scans, enriches or edits a Unit profile; the CLI and `/atlas-enrich` stay the only writers, so the Map keeps being reviewable in git (ADR-0002). The server reads the Map home's `map.json` and serves it unchanged inside a small envelope with the Workspace name and path. The page derives the graph from it and holds no rules of its own.

- **Graph.** Units are nodes grouped by Repository; Calls, Depends on, Publishes/Consumes, Shares data store and Bundles are edges, and External systems and data stores are extra nodes. Components expand inside their Unit on demand. Extracted facts are drawn solid and Inferred facts dashed; Unresolved uses and Conflicts show as warning chips.
- **Rendering.** Cytoscape.js (MIT) with the fCoSE layout and its two dependencies, vendored and embedded with `go:embed`. No CDN and no build step.
- **Freshness.** The page polls one snapshot endpoint every few seconds; an ETag from the `map.json` modification time saves the transfer, so a rescan in another terminal shows up without a reload.
- **Local-only security.** Binds to `127.0.0.1` on a random free port unless `--port` is given. A per-run token travels in the URL fragment and is sent as a header on every API call. `Host` and `Origin` must be local, the CSP is `default-src 'self'` with no inline script or style, and all Map text is rendered as text, because it comes from repository files and Descriptors.

## Considered options

- **Static HTML export.** Rejected: it would be a generated file that changes on every scan, and it cannot follow a rescan. Orbit rejected it for needing writes; here the reason is freshness.
- **A hand-rolled SVG layout.** Rejected: automatic layout of grouped, directed graphs is the hard part, and a plain layout gets crowded on big Maps.
- **Mermaid.** Rejected: large, weak interactivity, and poor layout for dense graphs.
- **The ELK layered layout.** Deferred: cleaner for directed graphs, but a much bigger engine under a different licence. It can be added as a second layout.
- **A hosted service.** Rejected: the Map names private Repositories and internal URLs.

## Consequences

- A new front door, `atlas view`, and a new adapter, `internal/adapters/mapview`. It reads through `mapwriter` and the files already in the Map home.
- Third-party code is vendored and ships in the binary; its licence files ship with it and `docs/install.md` credits them.
- The HTTP handler is a trust boundary and gets its own tests.
