package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/retry"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// barrierProvider holds every Profile call until `want` of them are in flight, so a test can see all of
// the Units as active workers at once.
type barrierProvider struct {
	mu      sync.Mutex
	arrived int
	all     chan struct{}
	want    int
}

func newBarrierProvider(want int) *barrierProvider {
	return &barrierProvider{all: make(chan struct{}), want: want}
}

func (b *barrierProvider) Profile(_ context.Context, _ []byte) ([]byte, error) {
	b.mu.Lock()
	b.arrived++
	if b.arrived == b.want {
		close(b.all)
	}
	b.mu.Unlock()
	select {
	case <-b.all:
	case <-time.After(10 * time.Second):
		return nil, errors.New("barrier: not every Unit became active")
	}
	return []byte(`{"purpose":"Does work","capabilities":["Work"],"owningTeam":"team-a","stack":["Go"],"components":{}}`), nil
}

func TestEnrichOnATerminalDrawsTheBarTheCountsAndOneLinePerActiveWorker(t *testing.T) {
	ws := workspaceWithUnits(t, 3)
	withTerminalStderr(t)
	withProvider(t, newBarrierProvider(3))
	var out, errb bytes.Buffer
	if code := RunIO([]string{"-C", ws, "enrich", "--jobs", "3"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("exit %d:\n%s%s", code, out.String(), errb.String())
	}
	want := []string{"0/3 done", "retries 0", "failed 0", "acme/u00", "acme/u01", "acme/u02"}
	found := false
	for _, frame := range strings.Split(errb.String(), "\x1b[J") {
		ok := strings.Contains(frame, "[") && strings.Contains(frame, "]")
		for _, w := range want {
			ok = ok && strings.Contains(frame, w)
		}
		found = found || ok
	}
	if !found {
		t.Errorf("no redrawn frame shows a bar, %q:\n%q", want, errb.String())
	}
	for _, u := range []string{"acme/u00", "acme/u01", "acme/u02"} {
		if !strings.Contains(out.String(), "enriched "+u+"\n") {
			t.Errorf("stdout lacks the line %q:\n%s", "enriched "+u, out.String())
		}
	}
}

func withTerminalStdout(t *testing.T) {
	t.Helper()
	old := stdoutIsTerminal
	stdoutIsTerminal = func(io.Writer) bool { return true }
	t.Cleanup(func() { stdoutIsTerminal = old })
}

func TestEnrichWritesTheEnrichedLinesToStdoutWhenOnlyStdoutIsATerminal(t *testing.T) {
	ws := workspaceWithUnits(t, 2)
	withTerminalStdout(t)
	withPlainStderr(t)
	withProvider(t, &overlapProvider{})
	var out, errb bytes.Buffer
	if code := RunIO([]string{"-C", ws, "enrich", "--jobs", "1"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("exit %d:\n%s%s", code, out.String(), errb.String())
	}
	for _, u := range []string{"acme/u00", "acme/u01"} {
		if !strings.Contains(out.String(), "enriched "+u+"\n") {
			t.Errorf("stdout lacks %q:\n%s", "enriched "+u, out.String())
		}
		if strings.Contains(errb.String(), "enriched "+u) {
			t.Errorf("stderr holds %q:\n%s", "enriched "+u, errb.String())
		}
	}
}

func TestEnrichWritesTheEnrichedLinesToStdoutNotStderrWhenBothAreTerminals(t *testing.T) {
	ws := workspaceWithUnits(t, 2)
	withTerminalStdout(t)
	withTerminalStderr(t)
	withProvider(t, &overlapProvider{})
	var out, errb bytes.Buffer
	if code := RunIO([]string{"-C", ws, "enrich", "--jobs", "1"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("exit %d:\n%s%s", code, out.String(), errb.String())
	}
	for _, u := range []string{"acme/u00", "acme/u01"} {
		if !strings.Contains(out.String(), "enriched "+u+"\n") {
			t.Errorf("stdout lacks %q:\n%s", "enriched "+u, out.String())
		}
		if strings.Contains(errb.String(), "enriched "+u) {
			t.Errorf("stderr holds %q:\n%s", "enriched "+u, errb.String())
		}
	}
}

type panicProvider struct{}

func (panicProvider) Profile(context.Context, []byte) ([]byte, error) { panic("simulated crash") }

func TestEnrichClearsTheRegionWhenAWorkerPanicsAndRunRaisesItAgain(t *testing.T) {
	ws := workspaceWithUnits(t, 1)
	withTerminalStderr(t)
	withProvider(t, panicProvider{})
	var out, errb bytes.Buffer
	func() {
		defer func() {
			if recover() == nil {
				t.Error("RunIO returned, want the worker's panic raised again")
			}
		}()
		RunIO([]string{"-C", ws, "enrich", "--jobs", "1"}, strings.NewReader(""), &out, &errb)
	}()
	const clear = "\x1b[J"
	if !strings.Contains(errb.String(), "0/1 done") || !strings.HasSuffix(errb.String(), clear) {
		t.Errorf("stderr should end with the region cleared (%q), got:\n%q", clear, errb.String())
	}
}

// flakyUnitProvider fails one Unit for good with a Retryable failure and writes any other.
type flakyUnitProvider struct{ bad string }

func (f flakyUnitProvider) Profile(_ context.Context, in []byte) ([]byte, error) {
	if strings.Contains(string(in), `"`+f.bad+`"`) {
		return nil, retry.Retryable(errors.New("rate limited"))
	}
	return []byte(`{"purpose":"Does work","capabilities":["Work"],"owningTeam":"team-a","stack":["Go"],"components":{}}`), nil
}

// keptEnrichJournal reads the one Run journal a failed Enrichment run left behind.
func keptEnrichJournal(t *testing.T) *runjournal.Journal {
	t.Helper()
	dir, err := runjournal.Root()
	if err != nil {
		t.Fatal(err)
	}
	found, err := filepath.Glob(filepath.Join(dir, "*", "enrich.json"))
	if err != nil || len(found) != 1 {
		t.Fatalf("Run journals = %v, %v, want 1", found, err)
	}
	j, err := runjournal.Read(found[0])
	if err != nil {
		t.Fatal(err)
	}
	return j
}

// failThenResume runs Enrichment over three Units with acme/u01 failing for good, then runs it again with
// --resume. It returns the resumed run's stderr; the second run leaves its Run journal for keptEnrichJournal.
func failThenResume(t *testing.T) string {
	t.Helper()
	ws := workspaceWithUnits(t, 3)
	noSleep(t)
	withProvider(t, flakyUnitProvider{bad: "acme/u01"})
	var first bytes.Buffer
	if code := RunIO([]string{"-C", ws, "enrich", "--jobs", "1"}, strings.NewReader(""), io.Discard, &first); code == 0 {
		t.Fatalf("first run: exit 0, want a failed run that keeps its Run journal:\n%s", first.String())
	}
	var stderr bytes.Buffer
	if code := RunIO([]string{"-C", ws, "enrich", "--jobs", "1", "--resume"}, strings.NewReader(""), io.Discard, &stderr); code == 0 {
		t.Fatalf("resumed run: exit 0, want acme/u01 to fail again:\n%s", stderr.String())
	}
	return stderr.String()
}

func TestResumedEnrichProgressCountsMatchTheRunJournalAcrossRuns(t *testing.T) {
	withTerminalStderr(t)
	stderr := failThenResume(t)
	retries, failed, done := 0, 0, 0
	for _, it := range keptEnrichJournal(t).Items {
		retries += it.Attempts - 1
		switch it.Status {
		case runjournal.Failed:
			failed++
		case runjournal.Done:
			done++
		}
	}
	var last string
	for _, f := range strings.Split(stderr, "\x1b[J") {
		if strings.Contains(f, "/3 done") {
			last = f
		}
	}
	for _, w := range []string{fmt.Sprintf("%d/3 done", done), fmt.Sprintf("retries %d", retries), fmt.Sprintf("failed %d", failed)} {
		if !strings.Contains(last, w) {
			t.Errorf("last frame of the resumed run lacks %q (journal: %d done, %d retries, %d failed):\n%q", w, done, retries, failed, last)
		}
	}
	if done != 2 {
		t.Errorf("journal holds %d done Units, want 2 (the Units that finished before the resume)", done)
	}
}

func TestResumedEnrichFailedLineNamesTheAttemptsTheRunJournalHolds(t *testing.T) {
	withPlainStderr(t)
	stderr := failThenResume(t)
	attempts := 0
	for _, it := range keptEnrichJournal(t).Items {
		if it.Name == "acme/u01" {
			attempts = it.Attempts
		}
	}
	if attempts != 6 {
		t.Fatalf("journal holds %d attempts for acme/u01, want 6 (3 + 3)", attempts)
	}
	want := fmt.Sprintf("enrich: acme/u01 failed after %d attempts", attempts)
	if !strings.Contains(stderr, want) {
		t.Errorf("resumed run lacks %q:\n%s", want, stderr)
	}
	for _, u := range []string{"acme/u00", "acme/u02"} {
		if !strings.Contains(stderr, "enrich: "+u+" reused") {
			t.Errorf("resumed run lacks the reused line for %s:\n%s", u, stderr)
		}
	}
}

func TestEnrichOffATerminalWritesPlainLinesAndNoEscapeSequences(t *testing.T) {
	ws := workspaceWithUnits(t, 3)
	withPlainStderr(t)
	withProvider(t, &overlapProvider{})
	var out, errb bytes.Buffer
	if code := RunIO([]string{"-C", ws, "enrich", "--jobs", "1"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("exit %d:\n%s%s", code, out.String(), errb.String())
	}
	if strings.Contains(errb.String(), "\x1b") || strings.Contains(errb.String(), "\r") {
		t.Errorf("stderr holds control codes:\n%q", errb.String())
	}
	var got []string
	for _, l := range strings.Split(errb.String(), "\n") {
		if strings.HasPrefix(l, "enrich: ") {
			got = append(got, l)
		}
	}
	want := []string{
		"enrich: acme/u00 started", "enrich: acme/u00 done",
		"enrich: acme/u01 started", "enrich: acme/u01 done",
		"enrich: acme/u02 started", "enrich: acme/u02 done",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Work item event lines =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !strings.Contains(out.String(), "enriched acme/u00\n") {
		t.Errorf("stdout lacks the enriched lines:\n%s", out.String())
	}
}
