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
