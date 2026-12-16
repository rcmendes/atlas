package cli

import (
	"fmt"
	"io"
	"strings"
	"sync"
)

// barWidth is the number of cells in the progress bar.
const barWidth = 20

// progress shows how a run over Work items is going. On a terminal it keeps a redrawn region at the
// bottom of w: a bar with the done and total counts, the retry and failure counts, and one line per
// active worker. Anywhere else it writes one plain line per Work item event and no control codes.
//
// It knows nothing of scans, so Enrichment can drive it with its own Units. Its methods are safe for
// concurrent use, and as an io.Writer it takes log lines without letting them tear the region.
type progress struct {
	mu    sync.Mutex
	w     io.Writer
	tty   bool
	label string

	total, done, retries, failed int
	// active lists the Work items being processed, in the order they started.
	active []string
	// drawn is how many lines of the region are on screen.
	drawn int
}

// newProgress returns a display writing to w; tty chooses the redrawn region over plain lines, and
// label prefixes the plain lines and names the region.
func newProgress(w io.Writer, tty bool, label string) *progress {
	return &progress{w: w, tty: tty, label: label}
}

// Queued sets how many Work items the run has.
func (p *progress) Queued(total int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.total = total
	p.redraw()
}

// Started records a worker taking a Work item.
func (p *progress) Started(item string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.active = append(p.active, item)
	p.event("%s started", item)
}

// Carry adds retries that earlier runs of a resumed Work item already made, so the count matches the Run
// journal; it writes no line.
func (p *progress) Carry(retries int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.retries += retries
	p.redraw()
}

// Retried records a Work item being tried again; retry is the number of this retry, starting at 1.
func (p *progress) Retried(item string, retry int, reason string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.retries++
	p.event("%s retry %d: %s", item, retry, reason)
}

// Reused records a Work item whose result from an earlier run was kept.
func (p *progress) Reused(item string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.done++
	p.event("%s reused", item)
}

// Finished records a Work item that succeeded.
func (p *progress) Finished(item string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.done++
	p.deactivate(item)
	p.event("%s done", item)
}

// Failed records a Work item that failed after attempts tries.
func (p *progress) Failed(item string, attempts int, reason string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failed++
	p.deactivate(item)
	p.event("%s failed after %d attempts: %s", item, attempts, reason)
}

// Close takes the redrawn region off the screen; it writes nothing when the output is not a terminal.
func (p *progress) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clear()
}

// Write puts a log line above the region, so log output and the display do not overwrite each other.
func (p *progress) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clear()
	n, err := p.w.Write(b)
	if p.tty && len(b) > 0 && b[len(b)-1] != '\n' {
		// The region must start on a fresh line.
		fmt.Fprintln(p.w)
	}
	p.draw()
	return n, err
}

// Through returns a writer for another stream that shares the terminal with the region (stdout, when
// both are the same screen). Each write clears the region, goes to w and draws the region again, all under
// the display's lock, so the region is not torn and the text stays on w.
func (p *progress) Through(w io.Writer) io.Writer { return throughWriter{p: p, w: w} }

type throughWriter struct {
	p *progress
	w io.Writer
}

func (t throughWriter) Write(b []byte) (int, error) {
	t.p.mu.Lock()
	defer t.p.mu.Unlock()
	t.p.clear()
	n, err := t.w.Write(b)
	t.p.draw()
	return n, err
}

func (p *progress) deactivate(item string) {
	for i, a := range p.active {
		if a == item {
			p.active = append(p.active[:i], p.active[i+1:]...)
			return
		}
	}
}

// event writes a plain line, or redraws the region on a terminal. The caller holds mu.
func (p *progress) event(format string, args ...any) {
	if p.tty {
		p.redraw()
		return
	}
	fmt.Fprintf(p.w, "%s: %s\n", p.label, fmt.Sprintf(format, args...))
}

func (p *progress) redraw() {
	if !p.tty {
		return
	}
	p.clear()
	p.draw()
}

// clear erases the region: it moves the cursor to its first line and clears to the end of the screen.
func (p *progress) clear() {
	if !p.tty || p.drawn == 0 {
		return
	}
	fmt.Fprintf(p.w, "\x1b[%dA\r\x1b[J", p.drawn)
	p.drawn = 0
}

func (p *progress) draw() {
	if !p.tty || p.total == 0 {
		return
	}
	filled := min(barWidth, p.done*barWidth/p.total)
	bar := strings.Repeat("#", filled) + strings.Repeat("-", barWidth-filled)
	fmt.Fprintf(p.w, "%s [%s] %d/%d done  retries %d  failed %d\n", p.label, bar, p.done, p.total, p.retries, p.failed)
	for _, a := range p.active {
		fmt.Fprintf(p.w, "  %s\n", a)
	}
	p.drawn = 1 + len(p.active)
}
