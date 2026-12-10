package codeowners_test

import (
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/codeowners"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/testutil"
)

func TestLastMatchingRuleWinsAndUncoveredStaysBlank(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/orders", Rev: "abc", Tree: map[string]string{".github/CODEOWNERS": "# c\n/services/api/ @team-api # x\n/libs/ @team-libs\n"}}
	unit := func(p string) domain.UnitFact {
		return domain.UnitFact{UnitKey: domain.UnitKey("acme/orders/" + p), Path: p, Source: domain.Source{Repository: "acme/orders"}}
	}
	got, err := codeowners.Extractor{}.Extract(v, []domain.UnitFact{unit("services/api"), unit("libs/x"), unit("tools/y"),
		{UnitKey: "other/r", Source: domain.Source{Repository: "other/r"}}})
	if err != nil || len(got) != 2 || got[0].Owner != "team-api" || got[1].Owner != "team-libs" || got[0].Provenance != domain.Extracted {
		t.Fatal(err, got)
	}
}
