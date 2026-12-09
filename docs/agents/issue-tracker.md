# Issue tracker: Orbit

Issues for this repo live in Orbit, a Git-native issue tracker for coding agents. Tasks are Markdown on the board, served by the `orbit` CLI; the board is shared by every Git worktree.

## Vocabulary

- Orbit calls the unit a **Task**. A skill's "issue" is a Task; a "sub-issue" or "ticket" is a SubTask.
- A **spec** (or epic) is a top-level Task created with `--type epic`. Tickets go under it with `--parent <SPEC_ID>`. SubTasks are one level deep, and the parent waits for them.
- `type` is metadata: task, epic, spike, chore, decision. Epic is top-level only. `bug` and `enhancement` stay labels.

## Commands

- Publish a spec: `orbit add "Title" --type epic` with the body as the spec text.
- Publish a ticket under a spec: `orbit add "Title" --parent <SPEC_ID>`; add blockers with `--depends-on <ID>` or `orbit depend <ID> <DEP_ID>`. Cycles and unfinished dependencies are rejected.
- Publish many at once: `orbit batch --file plan.json` applies them in one commit, all or none.
- Find work: `orbit ready --json` and parse `data.tasks`. Use `--type epic` or `--exclude-type epic` to find or skip specs.
- Take work: `orbit ready --claim --by <agent>` or `orbit claim <ID> --by <agent>`; extend the lease with `orbit heartbeat <ID> --by <agent>`.
- Hand off: `orbit checkpoint <ID> --by <agent> --progress "..." --next "..."`. The record survives release and takeover.
- Finish or abandon: `orbit done <ID> --by <agent> --comment "..."` or `orbit cancel <ID> --by <agent>`. Never use `--force` on a parent with open SubTasks; it cancels them.
- Read: `orbit show <ID>` for the full body and acceptance criteria; `orbit tree <ID>` for a spec with its SubTasks and blockers; `orbit list` for humans, `--json` for automation.
- Label: `orbit label add <ID> <label>...` and `orbit label remove <ID> <label>...`; filter with `orbit list --label <label>`.
- Comment: `orbit comment add <ID> --body "..." --by <agent>` and `orbit comment list <ID>`.

## Rules

- The hold labels `needs-triage`, `needs-info` and `ready-for-human` keep a Task out of the ready queue and block claims until removed. `ready-for-agent`, `bug` and `enhancement` are neutral.
- Never edit Task files or their frontmatter directly; that bypasses dependency validation, leases and the write lock.
