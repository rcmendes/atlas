# Comments: atlas-qaww70

<!-- orbit:comment {"author":"rodrigomendes","created_at":"2026-12-10T00:52:32.204275Z"} -->
Map home (ADR-0006): when the root is a single git repository, `atlas setup` should offer an in-Repository Map (`.atlas/` in that Repository) as the default, via `atlas init` inside a mono-repo and the Workspace-agnostic skill. Now depends on those tickets.
<!-- /orbit:comment -->

<!-- orbit:comment {"author":"rodrigomendes","created_at":"2026-12-10T14:24:39.294317Z"} -->
Implemented atlas setup (init, scan, Map repository, skill install in one command; --yes, idempotent re-run, closing summary). Merged ticket/atlas-qaww70 into integration/atlas-6yd13e; go test ./... passes. Not covered: in-Repository Map default for a single-repo root (needs ATLAS-52/53 merged into the integration branch) and a real teramigo run.
<!-- /orbit:comment -->
