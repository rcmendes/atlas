# Comments: atlas-4v4cmc

<!-- orbit:comment {"author":"rodrigomendes","created_at":"2026-12-10T00:09:24.320591Z"} -->
Fixed on ticket/atlas-4v4cmc (fe76991). Took the decided alternative: a Repository view's SHA is now the newest first-parent commit that changed a mapped path (git log --name-only walk in gitrepo.scannedSHA), so commits touching only exclude: paths, the Map's own folder, spikes/examples/fixtures or .env files no longer move it. scan passes cfg.Exclude plus the Workspace folder's repo-relative path (mapFolderIn) into OpenRepository; ports.Skipped is now exported for reuse. Tests: CLI fixture with the Map inside the scanned repo (scan, commit only under atlas/, rescan -> identical map.json and repository page) and a gitrepo unit test. design.md documents the supported layout. Full go test ./... green.
<!-- /orbit:comment -->
