# Declaring Components in a Descriptor

Atlas extracts Components only where a manifest states them (Cargo, npm workspace members). A Tauri app has no such boundary, so `atlas doctor` warns about it and its parts come from a Descriptor (ADR-0008). Put `.atlas.yaml` at the Repository's root:

```yaml
units:
  - path: desktop/src-tauri        # the Unit, relative to the Repository root
    components:                    # paths are relative to the Unit
      - {path: src/vault,     name: Vault,     domains: [Security]}
      - {path: src/dictation, name: Dictation}
      - {path: src/store,     name: Store}
```

Each Component's key is the Unit key plus its path, such as `acme/app/desktop/src-tauri/src/vault`, and it is marked as stated by a Descriptor. Name only parts a planner would change on their own; skip layers like `ipc`. Descriptors always win over heuristics, so a Component declared here survives every scan.

Flutter packages and single Rust crates are expected to stay whole, and `atlas doctor` does not warn about them. Declare Components there only when a package has real feature areas.
