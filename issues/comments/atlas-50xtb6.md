# Comments: atlas-50xtb6

<!-- orbit:comment {"author":"impl-ATLAS-64","created_at":"2026-12-11T01:44:15.283488Z"} -->
Profiles store GlossaryHash; scan marks them stale with reason 'glossary changed' when it differs (any glossary change stales all profiles). Legacy profiles without the hash are not made stale. Commit bda3f9e; full suite passes.
<!-- /orbit:comment -->
