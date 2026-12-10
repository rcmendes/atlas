package glossary_test

import (
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/glossary"
	"github.com/rcmendes/atlas/internal/testutil"
)

func TestReadsTermsWithDefinitionOnNextLineOrInline(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/docs", Tree: map[string]string{"GLOSSARY.md": "# Glossary\n\n### Billing\n\n**Invoice**:\nA bill sent to a customer.\n_Avoid_: Bill\n\n**Plan**: A subscription tier.\n"}}
	got := glossary.Read(v)
	if len(got) != 2 || got[0].Term != "Invoice" || got[0].Definition != "A bill sent to a customer." || got[1].Term != "Plan" || got[1].Definition != "A subscription tier." || got[0].Repository != "acme/docs" {
		t.Fatalf("%+v", got)
	}
	if len(glossary.Read(testutil.FileTree{})) != 0 {
		t.Fatal("want none")
	}
}
