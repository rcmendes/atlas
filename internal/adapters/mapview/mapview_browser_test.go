package mapview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// chromeAvailable finds a Chrome or Chromium the test can drive.
func chromeAvailable() string {
	for _, p := range []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	for _, n := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

// snapshotRendered waits until the page has rendered its first snapshot. Until then the header is still filling in and
// the tabs move, so a click aimed before it can land beside its target and be lost.
var snapshotRendered = chromedp.WaitVisible(`//div[@id="status"][starts-with(., "Updated") or starts-with(., "Up to date")]`)

type probeResult struct {
	Groups []struct {
		Name  string `json:"name"`
		Count string `json:"count"`
		Open  bool   `json:"open"`
	} `json:"groups"`
	Anchors []struct {
		Text, Rel, Target string
	} `json:"anchors"`
	Plain     []string `json:"plain"`
	Imgs      int      `json:"imgs"`
	XSSAsText bool     `json:"xssAsText"`
	Reqs      []struct {
		Text, Anchor, Rel, Target string
	} `json:"reqs"`
	HintImgs int `json:"hintImgs"`
}

func TestDrawerEntryPointsInBrowser(t *testing.T) {
	chrome := chromeAvailable()
	if chrome == "" {
		t.Skip("Chrome or Chromium not found: skipping the Map view browser test")
	}
	dir := t.TempDir()
	raw, err := os.ReadFile(filepath.Join("testdata", "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "map.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: Handler(dir, "tok", ln.Addr().(*net.TCPAddr).Port), ReadHeaderTimeout: time.Second}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(),
		append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(chrome))...)
	defer cancelAlloc()
	ctx, cancel := chromedp.NewContext(alloc)
	defer cancel()

	var got probeResult
	const probe = `(() => {
	  const d = document.getElementById('drawer');
	  const groups = [...d.querySelectorAll('details.eps')].map(g => ({name: g.querySelector('.ep-name').textContent, count: g.querySelector('.ep-count').textContent, open: g.open}));
	  const anchors = [...d.querySelectorAll('.ep a')].map(a => ({Text: a.textContent, Rel: a.rel, Target: a.target}));
	  const plain = [...d.querySelectorAll('.ep')].filter(li => !li.querySelector('a')).map(li => li.textContent);
	  return {groups, anchors, plain, imgs: d.querySelectorAll('img').length,
	    reqs: [...d.querySelectorAll('li.req')].map(li => { const a = li.querySelector('a'); return {Text: li.textContent, Anchor: a ? a.textContent : '', Rel: a ? a.rel : '', Target: a ? a.target : ''}; }),
	    hintImgs: d.querySelectorAll('li.req img').length,
	    xssAsText: [...d.querySelectorAll('.ep code')].some(c => c.textContent === '<img src=x onerror=alert(1)>')};
	})()`
	if err := chromedp.Do(ctx, chromedp.Navigate("about:blank")); err != nil { // starts the browser, which a timeout must not wrap
		t.Fatal(err)
	}
	ctx, cancelT := context.WithTimeout(ctx, 30*time.Second)
	defer cancelT()
	err = chromedp.Do(ctx,
		chromedp.Navigate("http://"+ln.Addr().String()+"/#token=tok"),
		snapshotRendered,
		chromedp.Click(`#tab-index`),
		chromedp.WaitVisible(`#units tbody tr`),
		chromedp.Click(`//td[contains(.,"Ledger API")]`),
		chromedp.WaitVisible(`#drawer details.eps`),
	)
	if err != nil {
		t.Fatal(err)
	}
	if got, err = chromedp.Run(ctx, chromedp.Evaluate[probeResult](probe)); err != nil {
		t.Fatal(err)
	}

	byName := map[string]struct {
		Count string
		Open  bool
	}{}
	for _, g := range got.Groups {
		byName[g.Name] = struct {
			Count string
			Open  bool
		}{g.Count, g.Open}
	}
	if g := byName["ledger-api"]; g.Count != "15" || g.Open {
		t.Errorf("ledger-api group = %+v, want 15 entries, collapsed", g)
	}
	if g := byName["ledger.v1.Audit"]; g.Count != "2" || !g.Open {
		t.Errorf("gRPC group = %+v, want 2 entries, open", g)
	}
	if g := byName["Commands"]; g.Count != "2" || !g.Open {
		t.Errorf("Commands group = %+v, want 2 entries, open", g)
	}
	if len(got.Anchors) == 0 {
		t.Fatal("no Entry point anchors")
	}
	for _, a := range got.Anchors {
		if a.Rel != "noopener noreferrer" || a.Target != "_blank" {
			t.Errorf("anchor %q: rel=%q target=%q", a.Text, a.Rel, a.Target)
		}
		if a.Text == "GET /unsafe" {
			t.Error("a javascript: URL got an anchor")
		}
	}
	plain := map[string]bool{}
	for _, p := range got.Plain {
		plain[p] = true
	}
	for _, want := range []string{"GET /health", "GET /unsafe", "ledger serve"} {
		if !plain[want] {
			t.Errorf("%q should be plain text; plain = %v", want, got.Plain)
		}
	}
	if !got.XSSAsText || got.Imgs != 0 {
		t.Errorf("hostile operation name rendered as markup: asText=%v imgs=%d", got.XSSAsText, got.Imgs)
	}
	reqs := map[string][4]string{}
	for _, r := range got.Reqs {
		reqs[r.Text] = [4]string{r.Anchor, r.Rel, r.Target}
	}
	if r := reqs["LED-1 · Add invoice export"]; r != [4]string{"LED-1", "noopener noreferrer", "_blank"} {
		t.Errorf("linked Requirement with hint = %v; all = %v", r, got.Reqs)
	}
	if r, ok := reqs["LED-2"]; !ok || r[0] != "" {
		t.Errorf("Requirement without URL or hint should be plain text; all = %v", got.Reqs)
	}
	if r, ok := reqs["LED-3 · <img src=x onerror=alert(1)>"]; !ok || r[0] != "" || got.HintImgs != 0 {
		t.Errorf("javascript: URL or hostile hint mishandled; all = %v imgs=%d", got.Reqs, got.HintImgs)
	}
}

// manyUnitsMap is a Map of n Units named "Unit 000", "Unit 001", and so on.
func manyUnitsMap(t *testing.T, n int) []byte {
	t.Helper()
	units := make([]map[string]any, n)
	for i := range units {
		units[i] = map[string]any{
			"key": fmt.Sprintf("acme-co/many::u%03d", i), "displayName": fmt.Sprintf("Unit %03d", i),
			"kind": "Service", "repository": "acme-co/many", "path": fmt.Sprintf("u%03d", i),
		}
	}
	raw, err := json.Marshal(map[string]any{"repositories": []map[string]any{{"name": "acme-co/many"}}, "units": units})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestGraphStartsEmptyAndPlacesSearchedUnitsInBrowser(t *testing.T) {
	chrome := chromeAvailable()
	if chrome == "" {
		t.Skip("Chrome or Chromium not found: skipping the Map view browser test")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "map.json"), manyUnitsMap(t, 300), 0o644); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: Handler(dir, "tok", ln.Addr().(*net.TCPAddr).Port), ReadHeaderTimeout: time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("serve: %v", err)
		}
	}()
	defer srv.Close()

	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(),
		append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(chrome))...)
	defer cancelAlloc()
	ctx, cancel := chromedp.NewContext(alloc)
	defer cancel()
	if err := chromedp.Do(ctx, chromedp.Navigate("about:blank")); err != nil { // starts the browser, which a timeout must not wrap
		t.Fatal(err)
	}
	ctx, cancelT := context.WithTimeout(ctx, 30*time.Second)
	defer cancelT()

	text := func(sel string) string {
		s, err := chromedp.Run(ctx, chromedp.Text(sel))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	// place searches for q and chooses the result named name.
	place := func(q, name string) {
		t.Helper()
		if err := chromedp.Do(ctx,
			chromedp.SendKeys(`#q`, q),
			chromedp.WaitVisible(`#results`),
			chromedp.Click(fmt.Sprintf(`//ul[@id="results"]//button[normalize-space(.)=%q]`, name)),
			chromedp.WaitNotVisible(`#results`),
		); err != nil {
			t.Fatal(err)
		}
	}

	if err := chromedp.Do(ctx,
		chromedp.Navigate("http://"+ln.Addr().String()+"/#token=tok"),
		chromedp.WaitVisible(`#placed-count`),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := chromedp.Run(ctx, chromedp.Poll[bool](`document.getElementById('placed-count').textContent.includes('of 300')`)); err != nil {
		t.Fatal(err)
	}
	if got := text(`#placed-count`); got != "0 of 300 Units placed" {
		t.Errorf("on load: %q, want no Unit placed", got)
	}
	if got := text(`#empty`); !strings.Contains(got, "Search") {
		t.Errorf("empty graph should tell the developer to search, got %q", got)
	}
	drawn := func() string {
		v, err := chromedp.Run(ctx, chromedp.Evaluate[string](`String(document.getElementById('cy').getAttribute('data-units'))`))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if got := drawn(); got != "0" {
		t.Errorf("drawn Units on load = %s, want 0", got)
	}

	place("Unit 007", "Unit 007")
	if got := drawn(); got != "1" {
		t.Errorf("drawn Units after the first placement = %s, want 1", got)
	}
	if got := text(`#placed-count`); got != "1 of 300 Units placed" {
		t.Errorf("after the first search: %q, want 1 placed", got)
	}
	if got := text(`#placed`); !strings.Contains(got, "Unit 007") {
		t.Errorf("placed Units = %q, want Unit 007", got)
	}

	place("Unit 250", "Unit 250")
	if got := text(`#placed-count`); got != "2 of 300 Units placed" {
		t.Errorf("after the second search: %q, want 2 placed", got)
	}
	if got := drawn(); got != "2" {
		t.Errorf("drawn Units after the second placement = %s, want 2", got)
	}
	if got := text(`#placed`); !strings.Contains(got, "Unit 007") || !strings.Contains(got, "Unit 250") {
		t.Errorf("placed Units = %q, want the first Unit kept and the second added", got)
	}
}

// chainMap is a Map of n Units named "Unit 000", "Unit 001" and so on, where each Unit calls the next one,
// plus one Unit that no other Unit reaches.
func chainMap(t *testing.T, n int) []byte {
	t.Helper()
	key := func(i int) string { return fmt.Sprintf("acme-co/chain::u%03d", i) }
	unit := func(i int) map[string]any {
		return map[string]any{
			"key": key(i), "displayName": fmt.Sprintf("Unit %03d", i),
			"kind": "Service", "repository": "acme-co/chain", "path": fmt.Sprintf("u%03d", i),
		}
	}
	units := make([]map[string]any, 0, n+1)
	for i := 0; i < n; i++ {
		u := unit(i)
		if i+1 < n {
			u["calls"] = []map[string]any{{"to": key(i + 1), "via": "HTTP", "provenance": "Extracted"}}
		}
		units = append(units, u)
	}
	units = append(units, unit(n))
	raw, err := json.Marshal(map[string]any{"repositories": []map[string]any{{"name": "acme-co/chain"}}, "units": units})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestGraphExpandsAPlacedUnitByRevealDepthInBrowser(t *testing.T) {
	chrome := chromeAvailable()
	if chrome == "" {
		t.Skip("Chrome or Chromium not found: skipping the Map view browser test")
	}
	const chain = 7 // Unit 000 to Unit 006 call each other in a line; Unit 007 stands alone
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "map.json"), chainMap(t, chain), 0o644); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: Handler(dir, "tok", ln.Addr().(*net.TCPAddr).Port), ReadHeaderTimeout: time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("serve: %v", err)
		}
	}()
	defer srv.Close()

	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(),
		append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(chrome))...)
	defer cancelAlloc()
	ctx, cancel := chromedp.NewContext(alloc)
	defer cancel()
	if err := chromedp.Do(ctx, chromedp.Navigate("about:blank")); err != nil { // starts the browser, which a timeout must not wrap
		t.Fatal(err)
	}
	ctx, cancelT := context.WithTimeout(ctx, 30*time.Second)
	defer cancelT()

	text := func(sel string) string {
		t.Helper()
		s, err := chromedp.Run(ctx, chromedp.Text(sel))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	drawn := func() string {
		t.Helper()
		v, err := chromedp.Run(ctx, chromedp.Evaluate[string](`String(document.getElementById('cy').getAttribute('data-units'))`))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	// placedOnly checks that exactly the named Units are listed as placed.
	placedOnly := func(want ...int) {
		t.Helper()
		got := text(`#placed`)
		in := map[int]bool{}
		for _, i := range want {
			in[i] = true
		}
		for i := 0; i <= chain; i++ {
			if has := strings.Contains(got, fmt.Sprintf("Unit %03d", i)); has != in[i] {
				t.Errorf("Unit %03d placed = %v, want %v; placed list = %q", i, has, in[i], got)
			}
		}
	}
	// place searches for q and chooses the result named name.
	place := func(name string) {
		t.Helper()
		if err := chromedp.Do(ctx,
			chromedp.SendKeys(`#q`, name),
			chromedp.WaitVisible(`#results`),
			chromedp.Click(fmt.Sprintf(`//ul[@id="results"]//button[normalize-space(.)=%q]`, name)),
			chromedp.WaitNotVisible(`#results`),
		); err != nil {
			t.Fatal(err)
		}
	}
	// open loads the page afresh with Unit 003, the middle of the chain, placed and selected on its own through the
	// URL, since a search places a Unit with its neighbours. It goes through about:blank first: navigating to the URL
	// already open does not reload, and the placed Units would carry over.
	open := func() {
		t.Helper()
		u003 := url.QueryEscape("acme-co/chain::u003")
		if err := chromedp.Do(ctx,
			chromedp.Navigate("about:blank"),
			chromedp.Navigate("http://"+ln.Addr().String()+"/#token=tok&placed="+u003+"&selected="+u003),
			chromedp.WaitVisible(`#placed-count`),
		); err != nil {
			t.Fatal(err)
		}
		if _, err := chromedp.Run(ctx, chromedp.Poll[bool](`document.getElementById('placed-count').textContent.includes('of 8')`)); err != nil {
			t.Fatal(err)
		}
	}
	// expand reveals the placed Unit's neighbours within depth hops.
	expand := func(depth string) {
		t.Helper()
		if err := chromedp.Do(ctx,
			chromedp.WaitVisible(`#expand`),
			chromedp.SetValue(`#reveal-depth`, depth),
			chromedp.Click(`#expand`),
		); err != nil {
			t.Fatal(err)
		}
	}

	open()
	if got := drawn(); got != "1" {
		t.Fatalf("drawn Units before expanding = %s, want 1", got)
	}
	expand("1")
	if got := drawn(); got != "3" {
		t.Errorf("drawn Units after expanding by depth one = %s, want 3 (the Unit and its direct neighbours)", got)
	}
	if got := text(`#placed-count`); got != "3 of 8 Units placed" {
		t.Errorf("after depth one: %q, want 3 placed", got)
	}
	placedOnly(2, 3, 4)

	open()
	if got := text(`#placed-count`); got != "1 of 8 Units placed" {
		t.Fatalf("before expanding by depth two: %q, want only Unit 003 placed", got)
	}
	placedOnly(3)
	expand("2")
	if got := drawn(); got != "5" {
		t.Errorf("drawn Units after expanding by depth two = %s, want 5 (the neighbours' neighbours too)", got)
	}
	placedOnly(1, 2, 3, 4, 5)

	expand("2")
	if got := drawn(); got != "5" {
		t.Errorf("drawn Units after expanding by depth two again = %s, want 5 (no duplicates)", got)
	}
	if got := text(`#placed-count`); got != "5 of 8 Units placed" {
		t.Errorf("after expanding again: %q, want 5 placed", got)
	}

	// Expansions that overlap add each Unit once: depth one from Unit 003 draws 002..004, and placing
	// Unit 004 with its neighbours, then expanding it by depth one, adds only Unit 005.
	open()
	expand("1")
	place("Unit 004")
	expand("1")
	if got := drawn(); got != "4" {
		t.Errorf("drawn Units after two overlapping expansions = %s, want 4 (Units 002 to 005, none twice)", got)
	}
	if got := text(`#placed-count`); got != "4 of 8 Units placed" {
		t.Errorf("after two overlapping expansions: %q, want 4 placed", got)
	}
	placedOnly(2, 3, 4, 5)
	for _, i := range []int{2, 3, 4, 5} {
		if n := strings.Count(text(`#placed`), fmt.Sprintf("Unit %03d", i)); n != 1 {
			t.Errorf("Unit %03d listed %d times in the placed list, want once", i, n)
		}
	}
}
