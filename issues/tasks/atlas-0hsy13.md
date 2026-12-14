---
title: 'Flutter app to its Rust library: extract the native build-hook edge'
status: done
key: ATLAS-46
resolution: completed
type: story
priority: medium
checkpoint:
  by: rodrigomendes
  at: 2026-12-10T00:18:08.639666Z
  progress: Implemented pub-native-assets extraction, Bundles rendering, impact-playbook update, fixture and end-to-end tests; full go build/test passed; real teramigo scan validated
  next: Finish code review, commit, then mark done
repository: atlas
reporter: rodrigomendes
source_key: flutter-native-hook-edge
created_at: 2026-12-09T23:56:19.497070Z
updated_at: 2026-12-11T21:46:08.864474Z
resolved_at: 2026-12-10T00:22:26.343616Z
---

Found testing the atlas skill on teramigo (2026-12-09). The Map shows `teramigo` (Flutter App, `apoema-ai/teramigo-mobile`) and `teramigo-mobile-notes` (Rust Library, `apoema-ai/teramigo-mobile/rust`) with no Relationship between them. Impact analysis on `notes-core` therefore stops at `teramigo-mobile-notes` and misses the mobile app; the Scope brief only found the link through Inferred profile text.

How the link is made: not in `pubspec.yaml`. The app uses Dart native assets: `hook/build.dart` calls `RustBuilder` from `native_toolchain_rust` and declares `rust/Cargo.toml` as a build input, so the Rust crate is compiled into the app. The `pub` Extractor only reads `pubspec.yaml` dependencies, so it cannot see it.

Acceptance:
- When a pub package has `hook/build.dart` and depends on `native_toolchain_rust`, and that hook references a `Cargo.toml` inside the Repository, the Map records an Extracted edge from the App unit to that Cargo Library unit (Depends on, or Bundles if that fits the model better; decide and note it in the design).
- Source location points at `hook/build.dart`.
- Fixture test with a minimal Flutter package plus a `rust/` crate.
- On teramigo, Impact analysis of `notes-core` lists `teramigo` as an indirect user via `teramigo-mobile-notes` v0.5.0.
