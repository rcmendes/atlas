package core

import "testing"

func TestEffectiveEnrichmentFillsOnlyWhatWorkspaceYamlLeftOut(t *testing.T) {
	if got, want := (Enrichment{}).Effective(), (Enrichment{Provider: "anthropic", Model: "claude-sonnet-5-5", APIKeyEnv: "ANTHROPIC_API_KEY"}); got != want {
		t.Errorf("no block: Effective() = %+v, want %+v", got, want)
	}
	overrides := Enrichment{Model: "claude-opus-5-5", APIKeyEnv: "ATLAS_KEY"}
	if got := overrides.Effective(); got != (Enrichment{Provider: "anthropic", Model: "claude-opus-5-5", APIKeyEnv: "ATLAS_KEY"}) {
		t.Errorf("overrides lost: %+v", got)
	}
	if (Enrichment{}).Configured() || !overrides.Configured() {
		t.Error("Configured() must report whether workspace.yaml has an enrichment block")
	}
}
