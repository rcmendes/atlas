package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// agentRun runs `atlas -C ws enrich <args>` with stdin and returns exit code, stdout and stderr.
func agentRun(t *testing.T, ws, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := RunIO(append([]string{"-C", ws, "enrich"}, args...), strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

// claimToken claims the next Unit through the CLI and returns the Unit key and the Lease token.
func claimToken(t *testing.T, ws string, args ...string) (unit, token string) {
	t.Helper()
	code, out, errs := agentRun(t, ws, "", append([]string{"claim"}, args...)...)
	if code != 0 {
		t.Fatalf("enrich claim: exit %d:\n%s%s", code, out, errs)
	}
	var c struct {
		Unit  *struct{ Key string } `json:"unit"`
		Lease *struct{ Token string }
	}
	if err := json.Unmarshal([]byte(out), &c); err != nil || c.Unit == nil || c.Lease == nil {
		t.Fatalf("enrich claim printed %q (%v), want a Unit and a Lease", out, err)
	}
	return c.Unit.Key, c.Lease.Token
}

// runScan runs `atlas -C ws scan --root root` and returns exit code, stdout and stderr.
func runScan(t *testing.T, ws, root string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := RunIO([]string{"-C", ws, "scan", "--root", root}, strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

// waitPast sleeps ms milliseconds: the one real wait, for a Lease a test made 1ms long.
func waitPast(t *testing.T, ms int) {
	t.Helper()
	time.Sleep(time.Duration(ms) * time.Millisecond)
}

func TestClaimThenApplyWithTheTokenEnrichesTheUnit(t *testing.T) {
	ws := scannedWS(t)
	unit, token := claimToken(t, ws)
	if unit != "acme/orders" {
		t.Fatalf("claimed %q, want acme/orders", unit)
	}
	if code, _, errs := agentRun(t, ws, enrichReply, "apply", unit, "--token", token); code != 0 {
		t.Fatalf("apply with the token: exit %d:\n%s", code, errs)
	}
	code, out, errs := agentRun(t, ws, "", "claim")
	if code != 0 || !strings.Contains(errs, "no Unit pending") || !strings.Contains(out, `"unit": null`) {
		t.Fatalf("claim with nothing pending: exit %d, want 0 saying so:\n%s%s", code, out, errs)
	}
}

func TestApplyOfAClaimedUnitWithoutItsTokenIsRejected(t *testing.T) {
	ws := scannedWS(t)
	unit, _ := claimToken(t, ws)
	for _, args := range [][]string{{"apply", unit}, {"apply", unit, "--token", "forged"}} {
		code, _, errs := agentRun(t, ws, enrichReply, args...)
		if code == 0 || !strings.Contains(errs, "not claimed") {
			t.Errorf("atlas enrich %v: exit %d, want it rejected as not claimed:\n%s", args, code, errs)
		}
	}
}

func TestFailRecordsTheReasonAndTheNextClaimReportsIt(t *testing.T) {
	ws := scannedWS(t)
	unit, token := claimToken(t, ws)
	if code, _, errs := agentRun(t, ws, "", "fail", unit, "--token", token, "--reason", "no clone"); code != 0 {
		t.Fatalf("fail: exit %d:\n%s", code, errs)
	}
	code, out, errs := agentRun(t, ws, "", "claim")
	if code != 0 || !strings.Contains(out, "no clone") || !strings.Contains(out, "acme/orders") {
		t.Fatalf("claim after a failure: exit %d, want the failure reported:\n%s%s", code, out, errs)
	}
}

func TestAnExpiredLeaseReturnsTheUnitToTheNextClaim(t *testing.T) {
	ws := scannedWS(t)
	claimToken(t, ws, "--lease", "1ms")
	// The Lease is 1ms long; waiting past it is the one real sleep, and a longer wait cannot make it flaky.
	waitPast(t, 20)
	unit, _ := claimToken(t, ws)
	if unit != "acme/orders" {
		t.Fatalf("claim after expiry returned %q, want acme/orders again", unit)
	}
}

func TestScanIsRefusedWhileALeaseIsUnexpired(t *testing.T) {
	ws, root := scannedWSWithRoot(t)
	unit, token := claimToken(t, ws)
	code, _, errs := runScan(t, ws, root)
	if code == 0 || !strings.Contains(errs, "lease") {
		t.Fatalf("scan under an unexpired Lease: exit %d, want it refused naming the lease:\n%s", code, errs)
	}
	if code, _, errs := agentRun(t, ws, enrichReply, "apply", unit, "--token", token); code != 0 {
		t.Fatalf("apply: exit %d:\n%s", code, errs)
	}
	if code, _, errs := runScan(t, ws, root); code != 0 {
		t.Fatalf("scan once the run finished: exit %d:\n%s", code, errs)
	}
}

func TestClaimNeedsAMapAndApplyAndFailNeedTheirArguments(t *testing.T) {
	ws := scannedWS(t)
	for _, args := range [][]string{{"fail"}, {"fail", "acme/orders"}, {"claim", "--token", "x"}, {"apply", "acme/orders", "--lease", "5m"}} {
		if code, _, _ := agentRun(t, ws, "", args...); code == 0 {
			t.Errorf("atlas enrich %v: exit 0, want a usage error", args)
		}
	}
}

// A subscription user has no API key: atlas enrich --fresh still discards an unfinished agent Run journal, and a
// Unit that failed for good comes back with claim --retry-failed.
func TestSubscriptionUserRecoversAnAgentJournalWithoutAnAPIKey(t *testing.T) {
	ws := scannedWS(t)
	t.Setenv("ANTHROPIC_API_KEY", "")
	unit, token := claimToken(t, ws)
	if code, _, errs := agentRun(t, ws, "", "fail", unit, "--token", token, "--reason", "model refused"); code != 0 {
		t.Fatalf("fail: exit %d:\n%s", code, errs)
	}
	code, out, errs := agentRun(t, ws, "", "claim")
	if code != 0 || !strings.Contains(out, `"unit": null`) || !strings.Contains(errs, "claim --retry-failed") {
		t.Fatalf("claim after a permanent failure: exit %d, want a null unit and the --retry-failed hint:\n%s%s", code, out, errs)
	}
	back, backToken := claimToken(t, ws, "--retry-failed")
	if back != unit {
		t.Fatalf("claim --retry-failed claimed %q, want %q again", back, unit)
	}
	// The retried Unit is held under a live Lease, so a run is active and --fresh must wait for it to end.
	if code, _, errs := agentRun(t, ws, "", "--fresh"); code == 0 || !strings.Contains(errs, "running") {
		t.Fatalf("enrich --fresh under a live Lease: exit %d, want a refusal:\n%s", code, errs)
	}
	if code, _, errs := agentRun(t, ws, "", "fail", back, "--token", backToken, "--reason", "model refused again"); code != 0 {
		t.Fatalf("fail: exit %d:\n%s", code, errs)
	}
	code, out, errs = agentRun(t, ws, "", "--fresh")
	if code != 0 || !strings.Contains(errs, "discarded the Run journal") {
		t.Fatalf("enrich --fresh with no API key: exit %d, want 0 saying the journal was discarded:\n%s%s", code, out, errs)
	}
	code, out, errs = agentRun(t, ws, "", "status")
	if code != 0 || !strings.Contains(out, "no run is active") || strings.Contains(out, "pending:") {
		t.Errorf("status after --fresh: exit %d, want no run and no journal counts:\n%s%s", code, out, errs)
	}
}

func TestClaimTakesAllAndUnitButRefusesThemOnOtherSubcommands(t *testing.T) {
	ws := scannedWS(t)
	unit, token := claimToken(t, ws)
	if code, _, errs := agentRun(t, ws, enrichReply, "apply", unit, "--token", token); code != 0 {
		t.Fatalf("apply: exit %d:\n%s", code, errs)
	}
	// The Unit's profile is current now, so only --all or --unit queue it.
	if code, out, _ := agentRun(t, ws, "", "claim"); code != 0 || !strings.Contains(out, `"unit": null`) {
		t.Fatalf("plain claim after the apply: exit %d, want a null unit:\n%s", code, out)
	}
	if got, _ := claimToken(t, ws, "--unit", "acme/orders"); got != "acme/orders" {
		t.Errorf("claim --unit acme/orders claimed %q", got)
	}
	for _, args := range [][]string{{"apply", "acme/orders", "--all"}, {"fail", "acme/orders", "--unit", "x"}, {"status", "--all"}, {"apply", "acme/orders", "--retry-failed"}, {"status", "--retry-failed"}, {"pending", "--retry-failed"}} {
		if code, _, _ := agentRun(t, ws, enrichReply, args...); code == 0 {
			t.Errorf("atlas enrich %v succeeded, want a usage error", args)
		}
	}
}
