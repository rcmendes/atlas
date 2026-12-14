# Comments: atlas-vvqpct

<!-- orbit:comment {"author":"rodrigomendes","created_at":"2026-12-10T01:02:01.507614Z"} -->
Implemented deterministic product-area Domain inference: Knowledge repository docs/product/areas folders now attach Inferred Domains to token-matching Components or whole Units, with Descriptor/Extracted domains suppressing inference at the same level. INDEX rolls Component Domains up for discovery while map.json preserves exact attachment; unit pages explain product-area facts with provenance. Documented the rule in design/README/skill. Verified with go build ./..., go test ./... -count=1, and a real shallow scan of apoema-ai/teramigo-api plus teramigo-hub producing catalog, customers, discovery-portal, financial and scheduling domain assignments.
<!-- /orbit:comment -->
