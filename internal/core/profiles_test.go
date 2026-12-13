package core_test

import (
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

func TestUnknownTreeHashDoesNotMakeProfileStaleWithoutFactChange(t *testing.T) {
	prev := []core.MapUnit{{Key: "a/b", Fingerprint: "f1", Profile: &core.StoredProfile{Provenance: domain.Inferred, Fingerprint: "f1", TreeHash: ""}}}
	same := []core.MapUnit{{Key: "a/b", Fingerprint: "f1", TreeHash: "t2"}}
	core.CarryProfiles(prev, same, "")
	if same[0].Profile == nil || same[0].Profile.Stale {
		t.Fatalf("unchanged facts must not be stale: %+v", same[0].Profile)
	}
	changed := []core.MapUnit{{Key: "a/b", Fingerprint: "f2"}}
	core.CarryProfiles(prev, changed, "")
	if !changed[0].Profile.Stale {
		t.Fatal("changed facts with an unknown tree must be stale")
	}
}

func TestCarryProfilesGlossaryHash(t *testing.T) {
	prev := []core.MapUnit{{Key: "a/b", Fingerprint: "f", Profile: &core.StoredProfile{Provenance: domain.Inferred, Fingerprint: "f", GlossaryHash: "g1"}}}
	for _, tc := range []struct {
		hash  string
		stale bool
	}{{"g1", false}, {"g2", true}} {
		us := []core.MapUnit{{Key: "a/b", Fingerprint: "f"}}
		core.CarryProfiles(prev, us, tc.hash)
		if us[0].Profile.Stale != tc.stale || (tc.stale && core.ProfileProblem(us[0]) != "glossary changed") {
			t.Fatalf("%s: %+v", tc.hash, us[0].Profile)
		}
	}
	// Profiles stored before the hash existed are not made stale by it.
	old := []core.MapUnit{{Key: "a/b", Profile: &core.StoredProfile{Provenance: domain.Inferred, Fingerprint: "f"}}}
	us := []core.MapUnit{{Key: "a/b", Fingerprint: "f"}}
	core.CarryProfiles(old, us, "g9")
	if us[0].Profile.Stale {
		t.Fatal("legacy profile went stale")
	}
}

// An Atlas upgrade changes the fingerprint form while the tree is unchanged: the profile (no FingerprintVersion)
// goes stale once; after a rewrite (current version) the same tree and fingerprint stay fresh.
func TestFingerprintVersionUpgradeMakesProfileStaleOnce(t *testing.T) {
	prev := []core.MapUnit{{Key: "a/b", Fingerprint: "old", TreeHash: "t", Profile: &core.StoredProfile{Provenance: domain.Inferred, Fingerprint: "old", TreeHash: "t"}}}
	us := []core.MapUnit{{Key: "a/b", Fingerprint: "new", TreeHash: "t"}}
	core.CarryProfiles(prev, us, "")
	if !us[0].Profile.Stale {
		t.Fatal("upgrade with a changed fingerprint must stale the profile despite an unchanged tree")
	}
	u := us[0]
	u.Profile = nil
	if err := core.ApplyProfile(&u, domain.UnitProfile{Purpose: "p", Capabilities: []string{"c"}, Stack: []string{"go"}}, ""); err != nil {
		t.Fatal(err)
	}
	next := []core.MapUnit{{Key: "a/b", Fingerprint: "new", TreeHash: "t"}}
	core.CarryProfiles([]core.MapUnit{u}, next, "")
	if next[0].Profile.Stale {
		t.Fatal("rewritten profile must be fresh")
	}
}
