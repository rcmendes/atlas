# Atlas

Atlas maps a Workspace of git Repositories into a Map that AI agents read for Discovery, Impact analysis and Scope definition. The agreed design is in `docs/design.md`; vocabulary in `GLOSSARY.md`; decisions in `docs/adr/`.

## Agent skills

### Issue tracker

Track work with Orbit. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default triage roles (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`) are Orbit workflow statuses, moved with `orbit transition`, not labels. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

### Layout

Isolation and verify command: `docs/agents/layout.md`.

### Work tracking

Record claims, checkpoints and questions in Orbit. See `docs/agents/work-tracking.md`.
