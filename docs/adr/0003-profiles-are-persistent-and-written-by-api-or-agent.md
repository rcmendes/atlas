# Profiles are persistent state, written by an API run or by the user's agent

Enrichment can run in two modes: headless with an API key (API mode), or through a command or skill in the user's own agent harness (Agent mode), because many users have a subscription plan and no API key. So a scan cannot count on being able to enrich. Profiles are therefore kept as their own state in the catalog repository and are never rebuilt from scratch: each scan regenerates Extracted facts, carries Profiles forward, and marks a Profile stale when its Repository has changed since it was written. Both modes write Profiles through the same Atlas command, which validates them against one schema.

## Considered Options

- **Regenerate Profiles on every scan**: simpler, but needs an API key in every scan and rewrites unchanged Profiles at a cost.
- **API mode only**: shuts out subscription-only users.

## Consequences

Agent mode talks to Atlas through the CLI (`atlas enrich pending`, `atlas enrich apply`), which every supported harness can run from a shell. An MCP server, if added, wraps the same commands.
