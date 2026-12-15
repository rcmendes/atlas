package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

const enrichReply = `{"purpose":"Stores orders","capabilities":["Place orders"],"owningTeam":"team-sales","stack":["Rust"],"components":{}}`

func runEnrichWith(t *testing.T, ws string, flags ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := RunIO(append([]string{"-C", ws, "enrich"}, flags...), strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

// failedEnrichment leaves the Run journal of an Enrichment run whose only Unit failed.
func failedEnrichment(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	ws := scannedWS(t)
	withProvider(t, &fakeProvider{err: errors.New("boom")})
	if code, _, errs := runEnrich(t, ws); code == 0 {
		t.Fatalf("enrich with a failing provider exited 0:\n%s", errs)
	}
	return ws
}

func TestEnrichResumeRetriesTheFailedUnit(t *testing.T) {
	ws := failedEnrichment(t)
	f := &fakeProvider{reply: enrichReply}
	withProvider(t, f)
	code, out, errs := runEnrichWith(t, ws, "--resume")
	if code != 0 || !strings.Contains(out, "enriched acme/orders") || len(f.seen) != 1 {
		t.Fatalf("enrich --resume: exit %d, provider calls %d:\n%s%s", code, len(f.seen), out, errs)
	}
}

func TestPlainEnrichAfterAFailedRunOffersResumeAndFresh(t *testing.T) {
	ws := failedEnrichment(t)
	f := &fakeProvider{reply: enrichReply}
	withProvider(t, f)
	code, _, errs := runEnrichWith(t, ws)
	if code == 0 || !strings.Contains(errs, "--resume") || !strings.Contains(errs, "--fresh") || len(f.seen) != 0 {
		t.Fatalf("plain enrich: exit %d, provider calls %d, want a refusal offering --resume and --fresh:\n%s", code, len(f.seen), errs)
	}
}

func TestEnrichFreshDiscardsTheJournalAndQueuesTheUnitAgain(t *testing.T) {
	ws := failedEnrichment(t)
	f := &fakeProvider{reply: enrichReply}
	withProvider(t, f)
	if code, out, errs := runEnrichWith(t, ws, "--fresh"); code != 0 || len(f.seen) != 1 {
		t.Fatalf("enrich --fresh: exit %d, provider calls %d:\n%s%s", code, len(f.seen), out, errs)
	}
	// The run finished with no failures, so it kept no journal: a plain run is not refused.
	if code, _, errs := runEnrichWith(t, ws); code != 0 {
		t.Fatalf("enrich after a clean run: exit %d:\n%s", code, errs)
	}
}

func TestEnrichResumeAndFreshTogetherAreRefused(t *testing.T) {
	ws := failedEnrichment(t)
	code, _, errs := runEnrichWith(t, ws, "--resume", "--fresh")
	if code == 0 || !strings.Contains(errs, "--resume and --fresh cannot be used together") {
		t.Fatalf("exit %d, want the combination refused:\n%s", code, errs)
	}
}
