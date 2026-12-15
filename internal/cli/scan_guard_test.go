package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/cli"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// blockingExtractor holds the first extraction it sees until release is closed, so a scan can be
// observed while it is running. Later extractions pass through.
type blockingExtractor struct {
	entered chan struct{}
	release chan struct{}
	taken   *atomic.Bool
}

func (blockingExtractor) Name() string       { return "blocking" }
func (blockingExtractor) Stage() ports.Stage { return ports.Structure }
func (x blockingExtractor) Extract(ports.RepositoryView, []domain.UnitFact) ([]domain.UnitFact, error) {
	if x.taken.CompareAndSwap(false, true) {
		close(x.entered)
		<-x.release
	}
	return nil, nil
}

type scanOutcome struct {
	code        int
	out, errOut string
}

// startBlockedScan starts a scan of ws that stays running until the returned release is called, and
// returns once the scan is in its first Repository. The channel yields the scan's outcome.
func startBlockedScan(t *testing.T, root, ws string) (release func(), done <-chan scanOutcome) {
	t.Helper()
	x := blockingExtractor{entered: make(chan struct{}), release: make(chan struct{}), taken: new(atomic.Bool)}
	restore := cli.WithExtractors(x)
	t.Cleanup(restore)
	ch := make(chan scanOutcome, 1)
	go func() {
		code, out, errOut := scanCLI(root, ws)
		ch <- scanOutcome{code, out, errOut}
	}()
	select {
	case <-x.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the first scan did not reach its first Repository in 10s")
	}
	released := false
	release = func() {
		if !released {
			released = true
			close(x.release)
		}
	}
	t.Cleanup(release)
	return release, ch
}

func waitScan(t *testing.T, done <-chan scanOutcome) scanOutcome {
	t.Helper()
	select {
	case res := <-done:
		return res
	case <-time.After(10 * time.Second):
		t.Fatal("the first scan did not finish in 10s after it was released")
		return scanOutcome{}
	}
}

func TestSecondScanIsRefusedWhileTheFirstIsRunningAndDoesNotOfferResumeOrFresh(t *testing.T) {
	ownJournals(t)
	root, ws, _ := fixture(t)
	release, done := startBlockedScan(t, root, ws)

	for _, extra := range [][]string{nil, {"--resume"}, {"--fresh"}} {
		code, _, errOut := scanCLI(root, ws, extra...)
		if code == 0 || !strings.Contains(errOut, "another scan of this Workspace is running") {
			t.Errorf("scanCLI(%v) while the first scan runs: exit %d, want a refusal saying a scan is running:\n%s", extra, code, errOut)
		}
		if strings.Contains(errOut, "atlas scan --resume") || strings.Contains(errOut, "atlas scan --fresh") {
			t.Errorf("scanCLI(%v) refusal offers --resume or --fresh while the first scan is active:\n%s", extra, errOut)
		}
	}
	if got := journals(t); len(got) != 1 {
		t.Errorf("Run journals while the first scan runs = %v, want the running scan's journal kept", got)
	}

	release()
	if res := waitScan(t, done); res.code != 0 {
		t.Fatalf("first scan: exit %d: %s%s", res.code, res.out, res.errOut)
	}
	if got := journals(t); len(got) != 0 {
		t.Errorf("Run journals after the first scan finished = %v, want none", got)
	}
	if code, out, errOut := scanCLI(root, ws); code != 0 {
		t.Errorf("scan after the first one finished: exit %d: %s%s", code, out, errOut)
	}
}

func TestScansOfDifferentWorkspacesDoNotBlockEachOther(t *testing.T) {
	ownJournals(t)
	rootA, wsA, _ := fixture(t)
	rootB, wsB, _ := fixture(t)
	release, done := startBlockedScan(t, rootA, wsA)

	if code, out, errOut := scanCLI(rootB, wsB); code != 0 {
		t.Errorf("scan of a second Workspace while the first is running: exit %d: %s%s", code, out, errOut)
	}
	release()
	if res := waitScan(t, done); res.code != 0 {
		t.Errorf("first scan: exit %d: %s%s", res.code, res.out, res.errOut)
	}
}

// deadProcessID returns the id of a process that has already exited.
func deadProcessID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatalf("run a short-lived process to get a dead process id: %v", err)
	}
	return cmd.Process.Pid
}

// ownJournal returns the single Run journal the machine holds, for a test that edits it.
func ownJournal(t *testing.T) *runjournal.Journal {
	t.Helper()
	found := journals(t)
	if len(found) != 1 {
		t.Fatalf("Run journals = %v, want exactly 1", found)
	}
	j, err := runjournal.Read(found[0])
	if err != nil {
		t.Fatalf("runjournal.Read(%s): %v", found[0], err)
	}
	return j
}

func TestFailedScanLeavesAJournalNoProcessOwns(t *testing.T) {
	failedScan(t)
	if j := ownJournal(t); j.Active() || j.Owner != nil {
		t.Errorf("journal of a finished failed scan: Active() = %v, Owner = %+v, want no owner", j.Active(), j.Owner)
	}
}

func TestScanOverAJournalOfAProcessThatDiedOffersResumeAndFresh(t *testing.T) {
	root, ws := failedScan(t)
	cloneGhost(t, root)
	j := ownJournal(t)
	j.Owner = &runjournal.Owner{PID: deadProcessID(t)}
	if err := j.Save(); err != nil {
		t.Fatalf("Save() of the journal owned by a dead process: %v", err)
	}
	code, _, errOut := scanCLI(root, ws)
	if code == 0 || !strings.Contains(errOut, "atlas scan --resume") || !strings.Contains(errOut, "atlas scan --fresh") {
		t.Errorf("plain scan over a dead process's journal: exit %d, want a refusal offering --resume and --fresh:\n%s", code, errOut)
	}
	if code, out, errOut := scanCLI(root, ws, "--resume"); code != 0 {
		t.Errorf("scan --resume over a dead process's journal: exit %d: %s%s", code, out, errOut)
	}
}

func TestScanIsRefusedOverAJournalOwnedByARunningProcessEvenWithFresh(t *testing.T) {
	root, ws := failedScan(t)
	cloneGhost(t, root)
	j := ownJournal(t)
	j.Owner = &runjournal.Owner{PID: os.Getpid()}
	if err := j.Save(); err != nil {
		t.Fatalf("Save() of the journal owned by this process: %v", err)
	}
	for _, flag := range []string{"--resume", "--fresh"} {
		code, _, errOut := scanCLI(root, ws, flag)
		if code == 0 || !strings.Contains(errOut, "another scan of this Workspace is running") {
			t.Errorf("scan %s over a running process's journal: exit %d, want it refused:\n%s", flag, code, errOut)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(journals(t)[0]), "scan.json")); err != nil {
		t.Errorf("os.Stat(journal) after the refused scans: %v, want the journal kept", err)
	}
}
