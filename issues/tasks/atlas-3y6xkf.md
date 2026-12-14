---
title: 'Doctor cannot verify Repository clones for a local-only Map: persist the scan root'
status: done
key: ATLAS-62
resolution: completed
type: story
priority: low
repository: atlas
reporter: rodrigomendes
created_at: 2026-12-10T19:16:52.757370Z
updated_at: 2026-12-11T21:46:09.947428Z
resolved_at: 2026-12-10T19:46:41.787854Z
---

Found reviewing ATLAS-36. For a Map folder with no origin remote, 'atlas doctor' warns 'scan root cannot be determined' because Atlas does not record scan --root. Persist the scan root at scan time (e.g. Map metadata file) so doctor can check Repository clones without inference. Acceptance: after atlas setup/scan with --root, doctor verifies clones for a local-only Map with no warning.