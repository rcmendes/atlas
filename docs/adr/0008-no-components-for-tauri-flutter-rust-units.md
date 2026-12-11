# Extractors do not emit Components for Tauri, Flutter or Rust-crate Units

Status: accepted

In the teramigo Map only the API Unit has Components; the Tauri app, Flutter package and Rust crates have none, so their profiles have no per-Component sections.

We do not build Component extraction for these kinds. A Tauri app's natural parts (commands, windows) are not directories, a Flutter package has no module boundary beyond its own Unit, and each Rust workspace member is already its own Unit, so any Component we invented would duplicate a Unit or guess at a boundary. Instead `atlas doctor` warns about every Unit with zero Components and names the kind-specific workaround (declare Components in a Descriptor). Revisit if a real Map shows a Unit of these kinds where Component-level change detection is missed.
