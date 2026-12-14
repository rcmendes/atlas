---
title: Permalinks at the scanned SHA from the Repository remote
status: done
key: ATLAS-97
resolution: completed
type: task
priority: medium
labels:
- edge:merge
- kind:agent
links:
- type: blocks
  target: atlas-j7706t
parent: atlas-fhez64
verification: grep for the credential in map.json and unit markdown finds nothing
repository: atlas
reporter: rodrigomendes
source_key: bedrock:entry-points-links:03-permalinks
properties:
  touches:
    paths:
    - internal/scan
    - internal/adapters/gitrepo
    - internal/mapwriter
created_at: 2026-12-13T15:16:17.737945Z
updated_at: 2026-12-13T15:37:43.074302Z
resolved_at: 2026-12-13T15:37:43.074302Z
---

## What to build
Delivers US-05, US-06, US-07. The scan derives each Repository's web base from its remote (GitHub, GitLab and Bitbucket, SSH and HTTPS forms, user info removed) and gives every Entry point a URL to its file and line at the scanned SHA in that host's syntax, with the path URL-escaped. An Entry point with no line links to the whole file. Another host or no remote gives no URL, and the scan summary names that Repository and counts Entry points by Interface kind.

## Acceptance criteria
- [ ] Each of the 6 remote forms yields a URL that opens the file at the SHA with the line anchor in that host's syntax
- [ ] An unknown host or no remote gives no URL, and the scan summary names the Repository
- [ ] With remote `https://user:secret@github.com/org/repo.git`, neither `secret` nor `user:` appears anywhere in the Map
- [ ] Paths with spaces or special characters are escaped
