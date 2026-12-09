# Unit profiles are persistent state, written by an API run or by the user's agent

Enrichment can run in two modes: headless with an API key (API mode), or through a command or skill in the user's own agent harness (Agent mode), because many users have a subscription plan and no API key. So a scan cannot count on being able to enrich. Unit profiles are therefore kept as their own state in the Map repository and are never rebuilt from scratch: each scan regenerates Extracted facts, carries Unit profiles forward, and marks a Unit profile stale when files under its Unit's path changed and those changes altered the Unit's Extracted facts (a new Component, Interface, Entry point or dependency). Changes that leave the Extracted facts alone, such as edits inside a function body, do not stale a Unit profile; otherwise every Unit profile in an active Repository would be stale after every scan. Both modes write Unit profiles through the same Atlas command, which validates them against one schema.

## Considered Options

- **Regenerate Unit profiles on every scan**: simpler, but needs an API key in every scan and rewrites unchanged Unit profiles at a cost.
- **API mode only**: shuts out subscription-only users.

## Consequences

Agent mode talks to Atlas through the CLI (`atlas enrich pending`, `atlas enrich apply`), which every supported harness can run from a shell. An MCP server, if added, wraps the same commands.
