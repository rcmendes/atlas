# Extractors do not emit Components for Tauri, Flutter or Rust-crate Units

Status: accepted

In the teramigo Map only the API Unit has Components; the Tauri app, Flutter package and Rust crates have none, so their profiles have no per-Component sections.

We do not build Component extraction for these kinds. A Tauri app's natural parts (commands, windows) are not directories, a Flutter package has no module boundary beyond its own Unit, and each Rust workspace member is already its own Unit, so any Component we invented would duplicate a Unit or guess at a boundary. Instead `atlas doctor` warns about every Unit with zero Components and names the kind-specific workaround (declare Components in a Descriptor). Revisit if a real Map shows a Unit of these kinds where Component-level change detection is missed.

## Amendment (ATLAS-70)

Reviewed against the teramigo Map and repositories; the decision stands, refined per kind:

- **Tauri apps: Components only from a Descriptor.** The folders under `src-tauri/src` mix feature and layer names, and commands are not directories, so extraction would guess a boundary. `atlas doctor` keeps warning.
- **Flutter packages: no Components.** `lib/data`, `domain`, `ui` and `l10n` are layers, not Components as GLOSSARY defines them. A Descriptor may still declare feature areas. `atlas doctor` no longer warns.
- **Rust crates: no Components.** A Cargo workspace root already emits its members as Components; a single crate is one whole Unit, and a member that is its own Unit is not repeated. `atlas doctor` no longer warns.

Revisit if a Map shows a Unit where a planned feature could not be placed.
