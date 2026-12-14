# Comments: atlas-s2427e

<!-- orbit:comment {"author":"claude","created_at":"2026-12-11T19:04:24.113599Z"} -->
Behaviour change to confirm: a listed Repository with no clone is now kept and flagged, and setup then stops at the scan (exit 1, 'could not be opened'), like atlas scan. Before, a re-run silently dropped it and setup finished. Alternative if preferred: setup scans the rest and warns. Also: deleting internal:/knowledge: by hand is re-proposed on re-run; an empty key (knowledge: []) opts out.
<!-- /orbit:comment -->

<!-- orbit:comment {"author":"claude","created_at":"2026-12-11T19:32:59.895660Z"} -->
Merged in PR #17: setup re-runs merge into workspace.yaml (bootstrap.Update/UpdateRepository); hand edits and comments kept, new clones added, missing clones kept and flagged.
<!-- /orbit:comment -->
