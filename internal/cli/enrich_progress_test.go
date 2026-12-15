package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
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
