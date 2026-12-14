---
title: 'Setup defects: help, prompts, hints, default model, PATH line'
status: done
key: ATLAS-74
resolution: completed
type: story
priority: medium
labels:
- needs-triage
parent: atlas-ae0pay
repository: atlas
reporter: rodrigomendes
source_key: setup-ergonomics:defects
created_at: 2026-12-11T18:54:51.355271Z
updated_at: 2026-12-12T03:02:15.332870Z
resolved_at: 2026-12-12T03:02:15.332870Z
---

Problem
-------
Small defects found while reviewing setup: `atlas`, `--help` and `<cmd> --help` print the 17-line usage wall and exit 1; y/n prompts treat a typed `yes` as abort while `map init` requires exactly `yes`; the missing-workspace.yaml hint suggests `atlas init --root <Map folder>` and cites a README section that does not exist; the workspace.yaml template suggests `claude-sonnet-4-5`; In-Repository setup skips Requirement-pattern detection; install.sh only says the prefix is not on PATH.

Acceptance
----------
• `-h`/`--help` per command prints that command's usage with flag descriptions and exits 0; bare `atlas` prints a short command list.
• Every confirmation accepts y/yes (case-insensitive); publishing still needs an explicit yes.
• The missing-workspace.yaml error names the right next command and no nonexistent doc section.
• The template suggests a current Sonnet model.
• In-Repository setup runs Requirement-pattern detection like dedicated setup.
• install.sh prints the exact shell line to add the prefix to PATH, as doctor does.