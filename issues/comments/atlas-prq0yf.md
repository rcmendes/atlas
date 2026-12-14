# Comments: atlas-prq0yf

<!-- orbit:comment {"author":"rodrigomendes","created_at":"2026-12-09T23:48:55.997918Z"} -->
Seen 2026-12-09: `atlas install --map` accepted a mistyped URL (teamigo-hub) and wrote it into the skill and /atlas-enrich with no check. Install should verify the URL (git ls-remote) and warn, and doctor should flag a Map URL that does not resolve or lacks the Workspace folder.
<!-- /orbit:comment -->

<!-- orbit:comment {"author":"rodrigomendes","created_at":"2026-12-10T14:52:40.586176Z"} -->
atlas doctor now checks version, PATH, git, gh (warn), installed skill and /atlas-enrich per harness (missing files, placeholders, Map URL not matching the Map origin), workspace.yaml validity, Enrichment API key, last scan, Map repo and whether origin resolves. Merged into integration/atlas-6yd13e; go test ./... passes. Not done: 'Repositories cloned under the root' (no root is recorded), 'remote lacks the Workspace folder', and the install-time ls-remote warning.
<!-- /orbit:comment -->
