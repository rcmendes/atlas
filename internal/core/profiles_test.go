package core_test

import (
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

func TestUnknownTreeHashDoesNotMakeProfileStaleWithoutFactChange(t *testing.T) {
	prev := []core.MapUnit{{Key: "a/b", Fingerprint: "f1", Profile: &core.StoredProfile{Provenance: domain.Inferred, Fingerprint: "f1", TreeHash: ""}}}
	same := []core.MapUnit{{Key: "a/b", Fingerprint: "f1", TreeHash: "t2"}}
	core.CarryProfiles(prev, same)
	if same[0].Profile == nil || same[0].Profile.Stale {
		t.Fatalf("unchanged facts must not be stale: %+v", same[0].Profile)
	}
	changed := []core.MapUnit{{Key: "a/b", Fingerprint: "f2"}}
	core.CarryProfiles(prev, changed)
	if !changed[0].Profile.Stale {
		t.Fatal("changed facts with an unknown tree must be stale")
	}
}
