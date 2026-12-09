package ghpr

import "testing"

func TestParseGhJSON(t *testing.T) {
	prs, err := parse([]byte(`[{"number":4,"title":"REQ-2 title","body":"Implements REQ-1","mergeCommit":{"oid":"abc"},"files":[{"path":"a/b.go"}]}]`))
	if err != nil || len(prs) != 1 || prs[0].Number != 4 || prs[0].Title != "REQ-2 title" || prs[0].MergeSHA != "abc" || prs[0].Files[0] != "a/b.go" {
		t.Fatal(err, prs)
	}
}
