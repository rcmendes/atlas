# Workspace profiles live in workspace.yaml, and cloning core Repositories is an explicit command

A Workspace profile tells Atlas three things: which Repositories are core, which git owners count as its own, and which owners and Repositories Atlas must never expand into. A Workspace can hold several named Workspace profiles. They are new keys in the Workspace's existing `workspace.yaml`, not separate files. They take over the `repositories`, `internal` and `knowledge` keys, which carried part of this meaning.

A profile's core Repositories are listed by hand as remote URLs; Atlas does not discover them from a git host. Its exclusion set names git owners and Repository name globs. Paths inside a Repository stay with the existing `exclude` key.

A Workspace still has one Map, covering the union of its profiles' core Repositories. Profiles steer cloning and classification; they do not split the Map. A dependency is Internal when it comes from an owner that any profile counts as its own, or matches a name prefix that any profile declares. Those owner and prefix lists replace the whole `internal` block. Knowledge repositories are listed in profiles like any core Repository, with a flag marking them, and replace the `knowledge` key. A profile that lists a core Repository under an owner that any profile excludes makes `workspace.yaml` invalid; neither side wins. A command that names no profile applies all of them.

The profiles' core lists replace the top-level `repositories` key: a Workspace's Repositories are the union of them. A `workspace.yaml` in the old form, with `repositories` or `internal.git_orgs`, is refused with a hint showing the new form. It is not read as an implicit profile. A scan maps only listed core Repositories. A clone in the scan root that no profile lists, or that belongs to an excluded owner, is skipped and named in the scan summary. The Map records, for each Repository, the profiles that list it.

A Git owner is a host plus a namespace path, and it covers subgroups. An excluded owner's packages and services are never Internal, even when a name prefix matches, and they are never reported as Unresolved uses. Uses of them are still recorded by name as External library or External system. Naming a profile never changes what a scan maps: a scan always maps every profile, and a named profile narrows only cloning, the Map view and queries.

`atlas clone` clones exactly the listed core Repositories that are missing from the clone folder. It never fetches or pulls a Repository that is already cloned. `atlas sync` is the one command that refreshes existing clones. It does everything `atlas clone` does, then fast-forwards the current branch of each core Repository already cloned, only when that branch tracks an upstream. It never switches branches. A clone with uncommitted changes, a diverged branch, a detached HEAD or a branch with no upstream is skipped and named, and its files are never touched. This follows the fast-forward-only pull Atlas already uses to refresh a Map home. The CI template keeps `atlas clone`, because a CI runner starts empty. Neither command ever follows Unresolved uses to find more, even when they point at an owner that a profile counts as its own.

The folder that holds the clones stays per machine, in the Workspace list (ADR-0010). Atlas clones missing core Repositories only when a person or pipeline runs an explicit command. A scan never touches the network. On a new machine or in CI, the first run of `atlas clone` or `atlas sync` takes the folder and records it in the Workspace list. Remote URLs are used as written; SSH versus HTTPS is left to git's own `insteadOf` and credential configuration.

## Considered Options

- **One profile per Workspace, with several Workspaces for several profiles**: no new selection step, but a single Map could not offer different views over the same Repositories. Rejected.
- **Machine-level profiles that any Workspace can apply**: reusable, but there would be two sources of truth for the same ownership facts. Rejected.
- **A profile file that replaces workspace.yaml**: one model, but it would also absorb settings that are not about ownership, such as `exclude`, Extractor settings and Convention rules. Rejected.
- **Discovering core Repositories by owner through the host's API**: always complete, but it needs a token and network access, and it pulls in archived Repositories. Rejected for now.
- **One Map per profile**: each profile would be self-contained, but this redefines Workspace, multiplies Map homes, and duplicates Units that several profiles share. Rejected.
- **Keeping `internal.git_orgs` beside per-profile owners**: no migration, but two places would say the same thing. Rejected.
- **Reading the old form as one implicit profile, or shipping a migrate command**: nothing would break, but the code would carry two formats indefinitely. Rejected in favour of a hard break with a clear hint, while Atlas has few users.
- **Mapping every clone in the scan root unless excluded**: keeps the current behaviour, but then the core lists would not be the source of truth. Rejected.
- **Following Internal-looking Unresolved uses when cloning**: missing Repositories would be found automatically, but the set of Repositories could grow without anyone noticing. Rejected.
- **The clone folder in the shared configuration**: one path for everyone, but it breaks on machines with different layouts and reverses ADR-0010. Rejected.
- **URL rewrites in the profile for CI**: works without git configuration, but Atlas would take on credential concerns. Rejected.
- **Scanning only a named profile**: faster partial scans, but they would have to merge into the Map without dropping other profiles' Units. Rejected.
- **Refreshing existing clones from `atlas clone`, or a `--sync` flag on it**: one command, but it blurs the guarantee that `atlas clone` never touches a work tree. Rejected in favour of a separate `atlas sync`.
- **`atlas sync` always fast-forwarding the default branch**: scans would see the default branch everywhere, but it would switch branches under the user's feet. Rejected.
- **Cloning during scan**: no setup step, but the scan would gain network side effects and new ways to fail. Rejected.

## Consequences

Every existing `workspace.yaml`, the CI template and `atlas repos` must move to the new form in the same release. The CI template's shell clone loop can then be replaced by the new command. Owner lists ship empty, so no default names a real organisation (ADR-0015).
