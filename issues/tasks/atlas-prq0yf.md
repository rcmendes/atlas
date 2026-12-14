---
title: 'atlas doctor: check the install and say what is missing'
status: done
key: ATLAS-43
resolution: completed
type: story
priority: medium
links:
- type: blocks
  target: atlas-mss0pc
- type: blocks
  target: atlas-zrk1a2
- type: blocks
  target: atlas-v7nyxm
parent: atlas-6yd13e
repository: atlas
reporter: rodrigomendes
source_key: setup-doctor
created_at: 2026-12-09T22:32:57.597989Z
updated_at: 2026-12-11T21:43:25.880482Z
resolved_at: 2026-12-10T14:52:40.586176Z
---

The user could not tell what was installed (binary, skill, enrich command, Map clone, workspace.yaml).

`atlas doctor [--workspace <dir>]` reports pass/fail with a fix per line:
- binary on PATH in the user's shell, version;
- `git`, `gh` signed in (needed for pull request history), Anthropic API key if API mode is configured;
- `workspace.yaml` present and valid, Repositories cloned under the root;
- Map is a git repo with a remote, last scan time;
- skill and `/atlas-enrich` installed per harness, and their Config has no placeholder values.
Exit code non-zero when something blocks a Job.
