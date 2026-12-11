---
status: accepted
---

# One skill finds every Workspace through the Workspace list

Until v0.16 a dedicated Map was wired into a Workspace-specific `atlas` skill, with the Workspace name and folder baked into it. A harness holds only one `atlas` skill, so the second `atlas setup` on a machine silently replaced the first Workspace's skill. That left the first Map unreachable for agents, and it blocked the Workspace-agnostic skill an In-Repository Map needs. Most real machines hold several Workspaces (several products plus work), so we drop the Workspace-specific skill. Every layout now uses the one skill that matches the checkout's `origin` against the Workspace list (`~/.atlas/workspaces.yaml`).

- **`atlas setup` always records the Workspace in the Workspace list**: dedicated local, dedicated published and In-Repository alike. `atlas install` only writes the skill and command files; it no longer carries Map configuration. Until `atlas join` replaces it, `atlas install --map <url|dir>` still records a Map home kept elsewhere.
- **The skill finds the Map in a fixed order**: the checkout's own `.atlas/`; then the entry whose `repositories` include the checkout's `origin`; then, only outside a git work tree, the entry whose recorded scan root contains the current folder, because cross-Repository planning often starts in the folder of clones. A Repository that no entry lists never matches by scan root. An In-Repository host cloned on this machine is read in place; any other remote home is cloned or pulled at `~/.atlas/<name>`.
- **A remote that is a local folder is listed as a `file://localhost/…` URL.** An absolute folder home means a local-only Map read in place, while a published Map, even on a shared filesystem, must be cloned and pulled.
- **Commands find the Workspace by name or from the current folder.** Inside any listed Repository or Map folder, `atlas scan`, `atlas enrich` and `atlas view` need no arguments; elsewhere a Workspace name selects one. The current folder is searched on disk first (a `workspace.yaml` in it, or `.atlas/workspace.yaml` at its git top-level), then through the Workspace list, so CI and scripts work on a machine with no list. A git-style `-C <dir>` replaces every `--workspace <dir>` flag.
- **The scan root is recorded in the Workspace list, not in `workspace.yaml`.** Where the clones sit is a fact about one machine, while `workspace.yaml` is shared through the Map home. `--root` stays as an override.
- **One location per Workspace: `~/.atlas/<name>`**, whether `setup` created the Map there or `atlas join` cloned it. The former `~/.atlas/<name>/<name>` nesting had no reason left.
- **A dedicated Map repository holds exactly one Workspace**, with its Map folder at the root. This replaces the "one folder in a Map repository" reading of `docs/design.md`: `join` infers the Map folder (`.` or `.atlas`), so `--path` and the CI template's loop over child folders go away. `atlas publish --github` makes one private repository per Workspace a single command.
- **`atlas scan` commits by itself in a dedicated Map repository**, which holds nothing but the Map, so every refresh is a reviewable commit without a `--commit` flag. It never commits into an In-Repository Map's host Repository.

## Considered options

- **A Map repository holding several Workspaces** (one `maps` repository with a folder per product): rejected. It needed `--path`, a naming heuristic for hidden versus visible folders, and a CI loop, while creating one private repository per Workspace is a single command.
- **One skill per Workspace** (`atlas-<name>`): rejected. Every Workspace adds a skill whose description competes for the agent's attention, and `/atlas-enrich` would need the same multiplication.
- **Keep the Workspace-specific skill and add the Workspace list beside it**: rejected. That keeps two lookup paths and the "kept" precedence between them, which is what made the In-Repository Map unreachable.

## Consequences

- This is a breaking change to the on-disk layout and to `install`'s flags (v0.x, no aliases). Re-running `atlas setup` migrates a machine: it moves `~/.atlas/<name>/<name>` up with its git history, lists the Workspace and installs the skill before scanning, so a scan that stops still leaves the Workspace reachable. `atlas doctor` detects a Workspace-specific skill or a `~/.atlas/<name>/<name>` folder and prints that command.
- `harness.Rewire` and the Workspace-specific skill assets go away; `atlas map init --remote` updates the Workspace list entry instead.
