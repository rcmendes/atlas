package scan_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/retry"
	"github.com/rcmendes/atlas/internal/runjournal"
	"github.com/rcmendes/atlas/internal/scan"
)

var errBusy = errors.New("repository is busy")

// fakeWaits is a retry wait that takes no time and remembers each delay asked for.
type fakeWaits struct {
	delays []time.Duration
	// onWait runs at each wait, before it returns; the test uses it to cancel the run.
	onWait func()
}

func (f *fakeWaits) wait(ctx context.Context, d time.Duration) error {
	f.delays = append(f.delays, d)
	if f.onWait != nil {
		f.onWait()
	}
	return ctx.Err()
}

// flakyOpen makes OpenRepository of the named Repository fail with a Retryable failure the first failures
// times, counting every call it gets.
func flakyOpen(deps *scan.Deps, name string, failures int, calls *int) {
	open := deps.OpenRepository
	deps.OpenRepository = func(dir string, n domain.RepositoryName, ex []string) (ports.RepositoryView, error) {
		if string(n) != name {
			return open(dir, n, ex)
		}
		*calls++
		if *calls <= failures {
			return nil, retry.Retryable(errBusy)
		}
		return open(dir, n, ex)
	}
}

func readJournal(t *testing.T, path string) map[string]runjournal.Item {
	t.Helper()
	j, err := runjournal.Read(path)
	if err != nil {
		t.Fatalf("runjournal.Read(%s): %v", path, err)
	}
	items := map[string]runjournal.Item{}
	for _, it := range j.Items {
		items[it.Name] = it
	}
	return items
}

func TestScanRetriesARepositoryThatFailsTwiceAndShowsTwoRetries(t *testing.T) {
	deps, root, ws, journal, writes := journalFixture(t, []string{"acme/a", "acme/b"})
	waits := &fakeWaits{}
	deps.Retry = retry.Policy{Wait: waits.wait}
	calls := 0
	flakyOpen(&deps, "acme/b", 2, &calls)
	summary, err := scan.RunWithSummary(root, ws, slog.Default(), deps)
	if err != nil {
		t.Fatalf("RunWithSummary error = %v, want the scan to succeed after 2 retries", err)
	}
	if calls != 3 {
		t.Errorf("OpenRepository(acme/b) called %d times, want 3", calls)
	}
	if summary.Retries != 2 {
		t.Errorf("Summary.Retries = %d, want 2", summary.Retries)
	}
	if got := summary.Repositories[1]; got.Name != "acme/b" || got.Retries != 2 {
		t.Errorf("Summary.Repositories[1] = %+v, want acme/b with 2 retries", got)
	}
	if got := summary.Repositories[0].Retries; got != 0 {
		t.Errorf("Summary.Repositories[0].Retries = %d, want 0", got)
	}
	if want := []time.Duration{time.Second, 2 * time.Second}; len(waits.delays) != 2 || waits.delays[0] != want[0] || waits.delays[1] != want[1] {
		t.Errorf("backoff waits = %v, want %v", waits.delays, want)
	}
	if len(*writes) != 1 {
		t.Errorf("Map written %d times, want 1", len(*writes))
	}
	if _, serr := os.Stat(journal); !os.IsNotExist(serr) {
		t.Errorf("os.Stat(%s) = %v, want the Run journal deleted after a clean run", journal, serr)
	}
}

func TestScanRecordsARepositoryFailingThreeTimesAsFailedAfterThreeAttemptsAndScansTheRest(t *testing.T) {
	deps, root, ws, journal, writes := journalFixture(t, []string{"acme/a", "acme/b", "acme/c"})
	waits := &fakeWaits{}
	deps.Retry = retry.Policy{Wait: waits.wait}
	calls := 0
	flakyOpen(&deps, "acme/b", 99, &calls)
	summary, err := scan.RunWithSummary(root, ws, slog.Default(), deps)
	if err == nil || !strings.Contains(err.Error(), "acme/b") || !strings.Contains(err.Error(), "Map left unchanged") {
		t.Fatalf("RunWithSummary error = %v, want it to name acme/b and say the Map is left unchanged", err)
	}
	if calls != 3 {
		t.Errorf("OpenRepository(acme/b) called %d times, want exactly 3", calls)
	}
	if len(*writes) != 0 {
		t.Errorf("Map written %d times, want the Map left unchanged", len(*writes))
	}
	if summary.Retries != 2 {
		t.Errorf("Summary.Retries = %d, want 2", summary.Retries)
	}
	items := readJournal(t, journal)
	b := items["acme/b"]
	if b.Status != runjournal.Failed || b.Attempts != 3 || !strings.Contains(b.Reason, "repository is busy") {
		t.Errorf("Work item acme/b = %+v, want failed after 3 attempts with its reason", b)
	}
	for _, n := range []string{"acme/a", "acme/c"} {
		if items[n].Status != runjournal.Done {
			t.Errorf("Work item %s = %+v, want done: one failing Repository must not stop the others", n, items[n])
		}
	}
}

func TestScanAttemptsAMissingCloneOnceWithoutWaiting(t *testing.T) {
	deps, root, ws, journal, _ := journalFixture(t, []string{"acme/a"}, "acme/ghost")
	waits := &fakeWaits{}
	deps.Retry = retry.Policy{Wait: waits.wait}
	opened := 0
	open := deps.OpenRepository
	deps.OpenRepository = func(dir string, n domain.RepositoryName, ex []string) (ports.RepositoryView, error) {
		if n == "acme/ghost" {
			opened++
		}
		return open(dir, n, ex)
	}
	if _, err := scan.RunWithSummary(root, ws, slog.Default(), deps); err == nil {
		t.Fatal("RunWithSummary error = nil, want the missing clone reported")
	}
	if opened != 0 || len(waits.delays) != 0 {
		t.Errorf("OpenRepository(acme/ghost) called %d times and waited %v, want neither: a missing clone is permanent", opened, waits.delays)
	}
	if g := readJournal(t, journal)["acme/ghost"]; g.Status != runjournal.Failed || g.Attempts != 1 {
		t.Errorf("Work item acme/ghost = %+v, want failed after 1 attempt", g)
	}
}

func TestScanAttemptsAPermanentOpenFailureOnce(t *testing.T) {
	deps, root, ws, journal, _ := journalFixture(t, []string{"acme/a"})
	waits := &fakeWaits{}
	deps.Retry = retry.Policy{Wait: waits.wait}
	calls := 0
	deps.OpenRepository = func(string, domain.RepositoryName, []string) (ports.RepositoryView, error) {
		calls++
		return nil, errors.New("acme/a: not a git repository")
	}
	if _, err := scan.RunWithSummary(root, ws, slog.Default(), deps); err == nil {
		t.Fatal("RunWithSummary error = nil, want the failure reported")
	}
	if calls != 1 || len(waits.delays) != 0 {
		t.Errorf("OpenRepository called %d times and waited %v, want 1 call and no wait", calls, waits.delays)
	}
	if a := readJournal(t, journal)["acme/a"]; a.Status != runjournal.Failed || a.Attempts != 1 {
		t.Errorf("Work item acme/a = %+v, want failed after 1 attempt", a)
	}
}

// historyView is a Repository view that can list commits, as a requirement scan needs.
type historyView struct{ view }

func (historyView) Commits() ([]domain.Commit, error) {
	return []domain.Commit{{SHA: "c1", Message: "ATL-1 first", Files: []string{"a.go"}}}, nil
}

// prFixture is a one-Repository scan whose Workspace has a Requirement pattern, so pull request history is read.
func prFixture(t *testing.T, pullRequests func(domain.RepositoryName, string) ([]ports.PullRequest, error)) (scan.Deps, string, string, *[]*core.History) {
	t.Helper()
	deps, root, ws, _, _ := journalFixture(t, []string{"acme/a"})
	names := []domain.RepositoryName{repoName(t, "acme/a")}
	deps.LoadWorkspace = func(string) (core.Workspace, error) {
		return core.Workspace{Repositories: names, RequirementPattern: regexp.MustCompile(`ATL-\d+`)}, nil
	}
	deps.OpenRepository = func(_ string, n domain.RepositoryName, _ []string) (ports.RepositoryView, error) {
		return historyView{view{n}}, nil
	}
	deps.PullRequests = pullRequests
	var histories []*core.History
	deps.WriteMap = func(_ string, _ []core.Repository, _ []core.MapUnit, h *core.History) error {
		histories = append(histories, h)
		return nil
	}
	return deps, root, ws, &histories
}

func TestScanRetriesARateLimitedPullRequestHistoryCallBeforeFallingBack(t *testing.T) {
	calls := 0
	deps, root, ws, histories := prFixture(t, func(domain.RepositoryName, string) ([]ports.PullRequest, error) {
		calls++
		if calls <= 2 {
			return nil, retry.RetryableAfter(errors.New("gh: API rate limit exceeded"), 5*time.Second)
		}
		return []ports.PullRequest{{Number: 7, Title: "ATL-1 add", Files: []string{"a.go"}}}, nil
	})
	waits := &fakeWaits{}
	deps.Retry = retry.Policy{Wait: waits.wait}
	summary, err := scan.RunWithSummary(root, ws, slog.Default(), deps)
	if err != nil {
		t.Fatalf("RunWithSummary error = %v, want success once the call passes", err)
	}
	if calls != 3 || summary.Retries != 2 {
		t.Errorf("PullRequests called %d times with %d retries in the summary, want 3 and 2", calls, summary.Retries)
	}
	if len(waits.delays) != 2 || waits.delays[0] != 5*time.Second {
		t.Errorf("waits = %v, want the Retry-After of 5s honoured", waits.delays)
	}
	if len(*histories) != 1 || (*histories)[0] == nil || (*histories)[0].Partial {
		t.Errorf("history = %+v, want it complete: pull requests were read", *histories)
	}
}

func TestScanFallsBackToCommitMessagesAfterPullRequestRetriesAndMarksHistoryPartial(t *testing.T) {
	calls := 0
	deps, root, ws, histories := prFixture(t, func(domain.RepositoryName, string) ([]ports.PullRequest, error) {
		calls++
		return nil, retry.Retryable(errors.New("gh: API rate limit exceeded"))
	})
	waits := &fakeWaits{}
	deps.Retry = retry.Policy{Wait: waits.wait}
	summary, err := scan.RunWithSummary(root, ws, slog.Default(), deps)
	if err != nil {
		t.Fatalf("RunWithSummary error = %v, want the scan to degrade to commit messages, not fail", err)
	}
	if calls != 3 || summary.Retries != 2 {
		t.Errorf("PullRequests called %d times with %d retries, want 3 and 2 before the fallback", calls, summary.Retries)
	}
	if len(*histories) != 1 || (*histories)[0] == nil || !(*histories)[0].Partial || (*histories)[0].Source != domain.CommitSource {
		t.Errorf("history = %+v, want partial from commit messages", *histories)
	}
}

func TestScanDoesNotRetryAPullRequestFailureThatIsNotRetryable(t *testing.T) {
	calls := 0
	deps, root, ws, histories := prFixture(t, func(domain.RepositoryName, string) ([]ports.PullRequest, error) {
		calls++
		return nil, errors.New("gh: not logged in")
	})
	waits := &fakeWaits{}
	deps.Retry = retry.Policy{Wait: waits.wait}
	if _, err := scan.RunWithSummary(root, ws, slog.Default(), deps); err != nil {
		t.Fatalf("RunWithSummary error = %v, want the fallback", err)
	}
	if calls != 1 || len(waits.delays) != 0 {
		t.Errorf("PullRequests called %d times and waited %v, want 1 call and no wait", calls, waits.delays)
	}
	if len(*histories) != 1 || (*histories)[0] == nil || !(*histories)[0].Partial {
		t.Errorf("history = %+v, want partial", *histories)
	}
}

func TestScanCancelledDuringABackoffIsInterruptedAndKeepsTheJournal(t *testing.T) {
	deps, root, ws, journal, writes := journalFixture(t, []string{"acme/a", "acme/b"})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	waits := &fakeWaits{onWait: cancel}
	deps.Retry = retry.Policy{Wait: waits.wait}
	calls := 0
	flakyOpen(&deps, "acme/a", 99, &calls)
	_, err := scan.RunWithOptions(ctx, root, ws, slog.Default(), deps, scan.Options{})
	if !errors.Is(err, scan.ErrInterrupted) {
		t.Fatalf("RunWithOptions error = %v, want scan.ErrInterrupted", err)
	}
	if calls != 1 || len(waits.delays) != 1 {
		t.Errorf("OpenRepository called %d times with waits %v, want 1 call and 1 wait before stopping", calls, waits.delays)
	}
	if len(*writes) != 0 {
		t.Errorf("Map written %d times, want none after an interrupt", len(*writes))
	}
	items := readJournal(t, journal)
	for _, n := range []string{"acme/a", "acme/b"} {
		if items[n].Status != runjournal.Pending {
			t.Errorf("Work item %s = %+v, want pending for --resume", n, items[n])
		}
	}
}

func TestScanRetriesARepositoryWhoseOpenFailsTwiceWithATransientIOErrorAndShowsTwoRetries(t *testing.T) {
	deps, root, ws, _, _ := journalFixture(t, []string{"acme/a", "acme/b"})
	deps.Retry = retry.Policy{Wait: (&fakeWaits{}).wait}
	open := deps.OpenRepository
	calls := 0
	deps.OpenRepository = func(dir string, n domain.RepositoryName, ex []string) (ports.RepositoryView, error) {
		if string(n) != "acme/b" {
			return open(dir, n, ex)
		}
		calls++
		if calls <= 2 {
			return nil, &os.PathError{Op: "read", Path: dir, Err: syscall.EIO}
		}
		return open(dir, n, ex)
	}
	summary, err := scan.RunWithSummary(root, ws, slog.Default(), deps)
	if err != nil {
		t.Fatalf("RunWithSummary error = %v, want the scan to succeed after 2 retries", err)
	}
	if calls != 3 || summary.Retries != 2 {
		t.Errorf("OpenRepository(acme/b) called %d times with %d retries in the summary, want 3 and 2", calls, summary.Retries)
	}
	if got := summary.Repositories[1]; got.Name != "acme/b" || got.Retries != 2 {
		t.Errorf("Summary.Repositories[1] = %+v, want acme/b with 2 retries", got)
	}
}

func TestScanAttemptsARepositoryWhoseOpenFailsWithAPermanentIOErrorOnce(t *testing.T) {
	deps, root, ws, _, _ := journalFixture(t, []string{"acme/a", "acme/b"})
	deps.Retry = retry.Policy{Wait: (&fakeWaits{}).wait}
	open := deps.OpenRepository
	calls := 0
	deps.OpenRepository = func(dir string, n domain.RepositoryName, ex []string) (ports.RepositoryView, error) {
		if string(n) != "acme/b" {
			return open(dir, n, ex)
		}
		calls++
		return nil, &os.PathError{Op: "open", Path: dir, Err: syscall.EACCES}
	}
	summary, _ := scan.RunWithSummary(root, ws, slog.Default(), deps)
	if calls != 1 || summary.Retries != 0 {
		t.Errorf("OpenRepository(acme/b) called %d times with %d retries, want 1 and 0", calls, summary.Retries)
	}
}
