package core_test

import (
	"regexp"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
)

func TestDetectRequirementPatternCoversMixedShapesAndReportsUnmatched(t *testing.T) {
	msgs := []string{
		"teramigo-13f2ag add login (#227)",
		"Teramigo-19lz fix cache",
		"teramigo-20ab refactor",
		"ADR-0048 record decision",
		"adr-0049 another",
		"ADR-0050 third",
		"chore: bump deps (#12)",
		"fix utf-8 handling",
		"Merge pull request #5 from x/y",
	}
	p, ok := core.DetectRequirementPattern(msgs)
	if !ok {
		t.Fatal("expected a proposal")
	}
	re := regexp.MustCompile(p.Pattern)
	for _, m := range msgs[:6] {
		if !re.MatchString(m) {
			t.Errorf("%q should match %s", m, p.Pattern)
		}
	}
	for _, m := range msgs[6:] {
		if re.MatchString(m) {
			t.Errorf("%q should not match %s", m, p.Pattern)
		}
	}
	if p.Matches != 6 || p.Total != 9 || len(p.Unmatched) != 3 || len(p.Examples) == 0 {
		t.Errorf("got %+v", p)
	}
}

func TestDetectRequirementPatternProposesNothingWithoutRecurringIDs(t *testing.T) {
	_, ok := core.DetectRequirementPattern([]string{"fix (#1)", "feat: x", "abc-12 once", "abc-13 twice", "co-authored-by x"})
	if ok {
		t.Fatal("no recurring ID shape, want no proposal")
	}
}
