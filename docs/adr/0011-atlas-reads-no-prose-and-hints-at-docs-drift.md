# Atlas reads no prose documents; it hints when Root docs changed

Atlas turns only deterministic signals into facts: manifests, specs, Dockerfiles, CODEOWNERS, Descriptors, the glossary and configured conventions. It never reads the content of prose documents such as `README.md`, `AGENTS.md` or ADRs, and enrichment receives Extracted facts and glossary terms, not raw files. Root docs are recorded by path so the agent writing a Unit profile can read them itself (see ADR 0003).

A rewritten README can make a Unit profile wrong without changing any Extracted fact, so by ADR 0003 the profile does not go stale. To keep that visible, the scan records a blob hash for each Root doc per Repository. `atlas enrich pending` reports "docs changed since this profile was written" as a separate, optional reason, distinct from stale. The agent decides whether a re-read is worth it.

## Considered Options

- **Feed prose to enrichment**: richer profiles, but adds prompt size, a new staleness trigger on every doc edit, and extraction-quality risk. Rejected.
- **Accept the drift silently**: simplest, but profiles can rot with no signal. Rejected.

## Consequences

The Map stores Root doc hashes, never their content. Docs drift never makes a Unit profile stale and never blocks a scan.
