<!-- BEGIN ORBIT INTEGRATION (managed by orbit setup) -->
## Orbit

We use Orbit, a Git-native issue tracker for coding agents. Issues live as Markdown on the board and are served by the `orbit` CLI; the board is shared by every Git worktree. This repository applies the `mattpocock` profile: the five triage roles are workflow statuses and transitions, not labels — see `docs/agents/triage-labels.md` for the mapping.

- To find actionable work, run `orbit ready --json` and parse `data.issues`. Only Issues in the `Ready` status appear there.
- To take work, run `orbit ready --claim --by <agent>` or `orbit claim <ID> --by <agent>`.
- To claim a known Issue and prepare its worktree, run `orbit claim <ID> --by <agent> --worktree`; it creates or reuses `.worktrees/<ID>` on `ticket/<ID>` in the Issue's Repository, and `--base <ref>` starts the branch at that ref (for example a spec's integration branch). If preparation fails after claiming, `CLAIM_WORKTREE_FAILED` means the claim remains active; fix the cause and retry.
- To hand off work, run `orbit checkpoint <ID> --by <agent> --progress "..." --next "..."`; the record survives release and takeover, and never affects readiness.
- Triage state moves with `orbit transition <ID> <role>`: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, and `wontfix`. `ready-for-human` work is assigned to a person with `orbit assign <ID> --to <name>` (assignee kind `human`), which takes it out of the agent queue.
- Closing an Issue as `wontfix` instead runs `orbit transition <ID> wontfix`, which records resolution `Won't Do`; `orbit reopen <ID>` returns it to the initial status.
- `type` is a Board-configured Issue type. This profile maps the `bug` category to type `bug` and `enhancement` to type `story`; pass `--type` on `orbit add` or `orbit update` rather than adding category labels.
- To label work, use `orbit label add <ID> <label>...` and `orbit label remove <ID> <label>...`; filter with `orbit list --label <label>` or `orbit list --unlabeled`. Labels are free-form metadata — triage state is a status, not a label.
- Never edit task frontmatter directly; that bypasses dependency validation, leases, and the write lock.
- Use `orbit show <ID>` to read acceptance criteria.
- Never use `done --force` or `cancel --force` on a parent with open sub-issues; it cancels them.
- Use `--type epic` or `--exclude-type epic` on `orbit ready` or `orbit list` to find or skip spec/epic containers. `--exclude-label epic` remains for legacy boards.
- Use `orbit tree <id>` to inspect one epic/spec with its sub-issues and blockers.
- Inside a member Repository, `orbit ready` and `orbit list` scope to it plus Board-wide Issues; `--all` widens to the whole Board.
- `orbit list` prints a table for humans; parse `--json` in automation. `orbit ready`, `orbit search`, `orbit digest`, and `orbit tree` print compact summary lines; `list`/`search` page with `--limit`/`--cursor`.

## Conventions

- **Create:** `orbit add "Title" -p high`. New Issues start in `Triage`.
- **Read:** `orbit show <ID> --json` returns the full Issue — body, labels, parent, dependents, and comments.
- **List:** `orbit list --json` for the board, `orbit ready --json` for claimable work.
- **Sub-issue:** `orbit add "Title" --parent <PARENT_ID>` files a child Issue; the parent waits for every descendant to resolve.
- **Blocking:** `orbit depend <ID> <DEP-ID>` adds a blocker. Use it only for real blockers — never for parentage; `--parent` does that.
- **Count open blockers:** `orbit tree <ID>` lists an Issue's sub-issues and blockers; `orbit ready --json` reports `blocking` per Issue.
- **Comment:** `orbit comment add <ID> --body "..." --by <agent>` and `orbit comment list <ID>`.
- **Close:** `orbit done <ID> --by <agent> --comment "..."` or `orbit cancel <ID> --by <agent>`; the note is recorded with the status change. Work closes through `orbit done`, not through PRs.

## When a skill says "publish to the issue tracker"

Create one Issue per ticket, blockers first, and capture the returned `data.id`:

```bash
orbit add "<title>" -p high --body-file -
```

Feed the Markdown body on stdin. A ticket ready for an agent starts in `Triage` and moves with `orbit transition <ID> ready-for-agent`. If the source is an existing Issue or spec, create each ticket as a sub-issue with `--parent <source-id>`; otherwise create top-level Issues, and use `--type epic` when publishing a spec or epic parent. Then use the returned ID for any dependent ticket. To add a blocking edge later, run `orbit depend <dependent-id> <blocker-id>`.

## When a skill says "fetch the relevant ticket"

```bash
orbit show <ID> --json
```

Use `orbit list --all --include-closed --json` to inspect the whole board. `orbit ready --json` lists only unclaimed Issues in the workflow's ready status whose dependencies are in a closed status category and which carry no hold label.

## Wayfinding operations

A map is a parent Issue labelled `wayfinder:map`; map membership is the parent edge, not a per-map label.

- **Map:** `orbit add "Wayfinder: <destination>" --label wayfinder:map --body-file - --json`. Find maps with `orbit list --label wayfinder:map --json`.
- **Child ticket:** one sub-issue per child with the map as its parent and one type label — `wayfinder:research`, `wayfinder:prototype`, `wayfinder:grilling`, or `wayfinder:task`: `orbit add "<child title>" --parent <map-id> --label wayfinder:task --body-file - --json`.
- **Blocking:** `orbit depend <task-id> <dependency-id>` — the first Issue cannot become Ready until the second is closed. Never use `depend` to record parentage; `--parent` does that, and the map waits for its sub-issues automatically.
- **Frontier query:** `orbit ready --parent <map-id> --json` (or `orbit list --parent <map-id> --json`) returns only that map's Ready sub-issues — the frontier, not the whole Board.
- **Claim:** `orbit claim <id> --by <agent>` or `orbit ready --parent <map-id> --claim --by <agent>`. Tracker assignees are not Orbit claims.
- **Resolve:** `orbit done <id> --by <agent>` or `orbit cancel <id> --by <agent>` each sub-issue as its work lands; the map becomes Ready when every sub-issue is closed, and `orbit done` closes it. Work closes through `orbit done`, not through PRs.
<!-- END ORBIT INTEGRATION -->
