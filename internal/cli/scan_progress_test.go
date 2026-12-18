package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/retry"
	"github.com/rcmendes/atlas/internal/runjournal"
)

const threeRepositories = "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n      - url: git@github.com:acme/ghost.git\n      - url: git@github.com:acme/billing.git\n"

// progressFixture clones three Repositories under root and lists them in workspace.yaml.
func progressFixture(t *testing.T) (root, ws string) {
	t.Helper()
	root, ws = summaryFixture(t)
	for _, name := range []string{"ghost", "billing"} {
		summaryClone(t, root, name, map[string]string{"Cargo.toml": "[package]\nname = \"" + name + "-api\"\nversion = \"0.1.0\"\n"})
	}
	summaryWrite(t, filepath.Join(ws, "workspace.yaml"), threeRepositories)
	return root, ws
}

func withPlainStderr(t *testing.T) {
	t.Helper()
	old := stderrIsTerminal
	stderrIsTerminal = func(io.Writer) bool { return false }
	t.Cleanup(func() { stderrIsTerminal = old })
}

// perRepositoryExtractor fails one Repository for good, with a Retryable failure, and another on its
// first call only; any other Repository is fine.
type perRepositoryExtractor struct {
	mu    *sync.Mutex
	calls map[domain.RepositoryName]int
}

func (perRepositoryExtractor) Name() string       { return "per-repository" }
func (perRepositoryExtractor) Stage() ports.Stage { return 0 }
func (p perRepositoryExtractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls[v.Name()]++
	switch {
	case v.Name() == "acme/orders", v.Name() == "acme/ghost" && p.calls[v.Name()] == 1:
		return nil, retry.Retryable(errors.New("git index is locked"))
	}
	return nil, nil
}

func withPerRepositoryExtractor(t *testing.T) {
	t.Helper()
	old := extractors
	x := perRepositoryExtractor{mu: &sync.Mutex{}, calls: map[domain.RepositoryName]int{}}
	extractors = func() []ports.Extractor { return append(old(), x) }
	t.Cleanup(func() { extractors = old })
}

// barrierExtractor holds every Repository's first Extract until `want` of them are in flight, so a
// test can see all of them as active workers at once.
type barrierExtractor struct {
	mu   *sync.Mutex
	seen map[domain.RepositoryName]bool
	all  chan struct{}
	want int
}

func (barrierExtractor) Name() string       { return "barrier" }
func (barrierExtractor) Stage() ports.Stage { return 0 }
func (b barrierExtractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	b.mu.Lock()
	if !b.seen[v.Name()] {
		b.seen[v.Name()] = true
		if len(b.seen) == b.want {
			close(b.all)
		}
	}
	b.mu.Unlock()
	select {
	case <-b.all:
	case <-time.After(10 * time.Second):
		return nil, errors.New("barrier: not every Repository became active")
	}
	return nil, nil
}

func TestScanOnATerminalDrawsTheBarTheCountsAndOneLinePerActiveWorker(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withTerminalStderr(t)
	noSleep(t)
	old := extractors
	b := barrierExtractor{mu: &sync.Mutex{}, seen: map[domain.RepositoryName]bool{}, all: make(chan struct{}), want: 3}
	extractors = func() []ports.Extractor { return append(old(), b) }
	t.Cleanup(func() { extractors = old })
	root, ws := progressFixture(t)
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root, "--jobs", "3"}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatalf("exit %d:\n%s", code, stderr.String())
	}
	want := []string{"0/3 done", "retries 0", "failed 0", "acme/orders", "acme/ghost", "acme/billing"}
	for _, frame := range strings.Split(stderr.String(), "\x1b[J") {
		ok := strings.Contains(frame, "[") && strings.Contains(frame, "]")
		for _, w := range want {
			ok = ok && strings.Contains(frame, w)
		}
		if ok {
			return
		}
	}
	t.Errorf("no redrawn frame shows a bar, %q:\n%q", want, stderr.String())
}

func TestScanOffATerminalWritesOnePlainLinePerWorkItemEventAndNoEscapeSequences(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withPlainStderr(t)
	noSleep(t)
	withPerRepositoryExtractor(t)
	root, ws := progressFixture(t)
	var stderr bytes.Buffer
	code := RunIO([]string{"-C", ws, "scan", "--root", root, "--jobs", "1"}, strings.NewReader(""), io.Discard, &stderr)
	if code == 0 {
		t.Fatalf("exit 0, want non-zero because acme/orders failed after its retries:\n%s", stderr.String())
	}
	if strings.Contains(stderr.String(), "\x1b") || strings.Contains(stderr.String(), "\r") {
		t.Errorf("stderr holds control codes:\n%q", stderr.String())
	}
	var got []string
	for _, l := range strings.Split(stderr.String(), "\n") {
		if strings.HasPrefix(l, "scan: ") {
			got = append(got, l)
		}
	}
	want := []string{
		"scan: acme/orders started",
		"scan: acme/orders retry 1: acme/orders: per-repository: git index is locked",
		"scan: acme/orders retry 2: acme/orders: per-repository: git index is locked",
		"scan: acme/orders failed after 3 attempts: acme/orders: per-repository: git index is locked",
		"scan: acme/ghost started",
		"scan: acme/ghost retry 1: acme/ghost: per-repository: git index is locked",
		"scan: acme/ghost done",
		"scan: acme/billing started",
		"scan: acme/billing done",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Work item event lines =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestScanOffATerminalWithSeveralJobsWritesLogAndEventLinesUnderOneLock(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withPlainStderr(t)
	noSleep(t)
	withPerRepositoryExtractor(t)
	root, ws := progressFixture(t)
	// A bytes.Buffer is not safe for concurrent use: the race detector flags a logger and a display
	// that write to it under different locks.
	var stderr bytes.Buffer
	code := RunIO([]string{"-C", ws, "scan", "--root", root, "--jobs", "3"}, strings.NewReader(""), io.Discard, &stderr)
	if code == 0 {
		t.Fatalf("exit 0, want non-zero because acme/orders failed after its retries:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "repository failed after its retries") {
		t.Errorf("log line missing:\n%s", stderr.String())
	}
}

func TestScanProgressCountsMatchTheRunJournal(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withTerminalStderr(t)
	noSleep(t)
	withPerRepositoryExtractor(t)
	root, ws := progressFixture(t)
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root, "--jobs", "1"}, strings.NewReader(""), io.Discard, &stderr); code == 0 {
		t.Fatalf("exit 0, want a failed scan that keeps its Run journal:\n%s", stderr.String())
	}
	dir, err := runjournal.Root()
	if err != nil {
		t.Fatal(err)
	}
	found, err := filepath.Glob(filepath.Join(dir, "*", "scan.json"))
	if err != nil || len(found) != 1 {
		t.Fatalf("Run journals = %v, %v, want 1", found, err)
	}
	j, err := runjournal.Read(found[0])
	if err != nil {
		t.Fatal(err)
	}
	retries, failed, done := 0, 0, 0
	for _, it := range j.Items {
		retries += it.Attempts - 1
		switch it.Status {
		case runjournal.Failed:
			failed++
		case runjournal.Done:
			done++
		}
	}
	frames := strings.Split(stderr.String(), "\x1b[J")
	var last string
	for _, f := range frames {
		if strings.Contains(f, "/3 done") {
			last = f
		}
	}
	for _, w := range []string{fmt.Sprintf("%d/3 done", done), fmt.Sprintf("retries %d", retries), fmt.Sprintf("failed %d", failed)} {
		if !strings.Contains(last, w) {
			t.Errorf("last frame lacks %q (journal: %d done, %d retries, %d failed):\n%q", w, done, retries, failed, last)
		}
	}
}

// keptScanJournal reads the one Run journal a failed scan left behind.
func keptScanJournal(t *testing.T) *runjournal.Journal {
	t.Helper()
	dir, err := runjournal.Root()
	if err != nil {
		t.Fatal(err)
	}
	found, err := filepath.Glob(filepath.Join(dir, "*", "scan.json"))
	if err != nil || len(found) != 1 {
		t.Fatalf("Run journals = %v, %v, want 1", found, err)
	}
	j, err := runjournal.Read(found[0])
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestResumedScanProgressCountsMatchTheRunJournalAcrossRuns(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withTerminalStderr(t)
	noSleep(t)
	withPerRepositoryExtractor(t)
	root, ws := progressFixture(t)
	var first bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root, "--jobs", "1"}, strings.NewReader(""), io.Discard, &first); code == 0 {
		t.Fatalf("first run: exit 0, want a failed scan that keeps its Run journal:\n%s", first.String())
	}
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root, "--jobs", "1", "--resume"}, strings.NewReader(""), io.Discard, &stderr); code == 0 {
		t.Fatalf("resumed run: exit 0, want acme/orders to fail again:\n%s", stderr.String())
	}
	j := keptScanJournal(t)
	retries, failed, done := 0, 0, 0
	for _, it := range j.Items {
		retries += it.Attempts - 1
		switch it.Status {
		case runjournal.Failed:
			failed++
		case runjournal.Done:
			done++
		}
	}
	var last string
	for _, f := range strings.Split(stderr.String(), "\x1b[J") {
		if strings.Contains(f, "/3 done") {
			last = f
		}
	}
	for _, w := range []string{fmt.Sprintf("%d/3 done", done), fmt.Sprintf("retries %d", retries), fmt.Sprintf("failed %d", failed)} {
		if !strings.Contains(last, w) {
			t.Errorf("last frame of the resumed run lacks %q (journal: %d done, %d retries, %d failed):\n%q", w, done, retries, failed, last)
		}
	}
}

func TestResumedScanFailedLineNamesTheAttemptsTheRunJournalHolds(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withPlainStderr(t)
	noSleep(t)
	withPerRepositoryExtractor(t)
	root, ws := progressFixture(t)
	var first bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root, "--jobs", "1"}, strings.NewReader(""), io.Discard, &first); code == 0 {
		t.Fatalf("first run: exit 0, want a failed scan that keeps its Run journal:\n%s", first.String())
	}
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "scan", "--root", root, "--jobs", "1", "--resume"}, strings.NewReader(""), io.Discard, &stderr); code == 0 {
		t.Fatalf("resumed run: exit 0, want acme/orders to fail again:\n%s", stderr.String())
	}
	attempts := 0
	for _, it := range keptScanJournal(t).Items {
		if it.Name == "acme/orders" {
			attempts = it.Attempts
		}
	}
	if attempts != 6 {
		t.Fatalf("journal holds %d attempts for acme/orders, want 6 (3 + 3)", attempts)
	}
	want := fmt.Sprintf("scan: acme/orders failed after %d attempts", attempts)
	if !strings.Contains(stderr.String(), want) {
		t.Errorf("resumed run lacks %q:\n%s", want, stderr.String())
	}
}
