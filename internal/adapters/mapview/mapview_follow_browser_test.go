package mapview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// TestGraphExpansionFollowsUsersProvidersOrBothInBrowser drives the Follow choice on a line of Units where
// Unit 000 calls Unit 001, which calls Unit 002, and so on: Units below a Unit use it, Units above it are its providers.
func TestGraphExpansionFollowsUsersProvidersOrBothInBrowser(t *testing.T) {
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
	ctx, cancelT := context.WithTimeout(ctx, 60*time.Second)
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
	// placedOnly checks that exactly the named Units are listed as placed and drawn.
	placedOnly := func(label string, want ...int) {
		t.Helper()
		got := text(`#placed`)
		in := map[int]bool{}
		for _, i := range want {
			in[i] = true
		}
		for i := 0; i <= chain; i++ {
			if has := strings.Contains(got, fmt.Sprintf("Unit %03d", i)); has != in[i] {
				t.Errorf("%s: Unit %03d placed = %v, want %v; placed list = %q", label, i, has, in[i], got)
			}
		}
		if n := drawn(); n != fmt.Sprint(len(want)) {
			t.Errorf("%s: drawn Units = %s, want %d", label, n, len(want))
		}
	}
	// open loads the page afresh and places Unit 003, the middle of the line.
	open := func() {
		t.Helper()
		if err := chromedp.Do(ctx,
			chromedp.Navigate("about:blank"),
			chromedp.Navigate("http://"+ln.Addr().String()+"/#token=tok"),
			chromedp.WaitVisible(`#placed-count`),
		); err != nil {
			t.Fatal(err)
		}
		if _, err := chromedp.Run(ctx, chromedp.Poll[bool](`document.getElementById('placed-count').textContent.includes('of 8')`)); err != nil {
			t.Fatal(err)
		}
		if err := chromedp.Do(ctx,
			chromedp.SendKeys(`#q`, "Unit 003"),
			chromedp.WaitVisible(`#results`),
			chromedp.Click(`//ul[@id="results"]//button[normalize-space(.)="Unit 003"]`),
			chromedp.WaitNotVisible(`#results`),
		); err != nil {
			t.Fatal(err)
		}
	}
	// choose sets the Follow choice and the reveal depth without expanding.
	choose := func(follow, depth string) {
		t.Helper()
		if err := chromedp.Do(ctx,
			chromedp.WaitVisible(`#follow-direction`),
			chromedp.SetValue(`#follow-direction`, follow),
			chromedp.SetValue(`#reveal-depth`, depth),
		); err != nil {
			t.Fatal(err)
		}
	}
	expand := func() {
		t.Helper()
		if err := chromedp.Do(ctx, chromedp.Click(`#expand`)); err != nil {
			t.Fatal(err)
		}
	}

	open()
	if got := text(`#follow-direction`); !strings.Contains(got, "Users") || !strings.Contains(got, "Providers") || !strings.Contains(got, "Both") {
		t.Errorf("Follow choice offers %q, want Users, Providers and Both", got)
	}

	for _, c := range []struct {
		follow, depth string
		want          []int
	}{
		{"users", "1", []int{2, 3}},
		{"providers", "1", []int{3, 4}},
		{"both", "1", []int{2, 3, 4}},
		{"users", "2", []int{1, 2, 3}},
		{"providers", "2", []int{3, 4, 5}},
		{"both", "2", []int{1, 2, 3, 4, 5}},
	} {
		open()
		choose(c.follow, c.depth)
		expand()
		placedOnly(fmt.Sprintf("following %s to depth %s", c.follow, c.depth), c.want...)
	}

	// The choice applies to the next expansion: changing it alone adds nothing, and each expansion follows the choice it was made with.
	open()
	choose("users", "1")
	expand()
	placedOnly("after following users", 2, 3)
	choose("providers", "1")
	placedOnly("after switching to providers, before expanding", 2, 3)
	expand()
	placedOnly("after then following providers", 2, 3, 4)
}

// forkMap is a Map where X and Y each use L, so L is a provider of both and X and Y are not related to each other.
func forkMap(t *testing.T) []byte {
	t.Helper()
	key := func(n string) string { return "acme-co/fork::" + strings.ToLower(n) }
	withCalls := func(n string, calls ...string) map[string]any {
		u := map[string]any{"key": key(n), "displayName": n, "kind": "Service", "repository": "acme-co/fork", "path": strings.ToLower(n), "calls": []map[string]any{}}
		for _, c := range calls {
			u["calls"] = append(u["calls"].([]map[string]any), map[string]any{"to": key(c), "via": "HTTP", "provenance": "Extracted"})
		}
		return u
	}
	raw, err := json.Marshal(map[string]any{"repositories": []map[string]any{{"name": "acme-co/fork"}},
		"units": []map[string]any{withCalls("L"), withCalls("X", "L"), withCalls("Y", "L")}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestExpansionFromAForkKeepsBothToTheUnionOfTheTwoWalksInBrowser: from X at depth 2, an undirected walk would reach Y
// through L, but Y neither uses X nor is used by it, so neither one-way walk nor their union reaches it.
func TestExpansionFromAForkKeepsBothToTheUnionOfTheTwoWalksInBrowser(t *testing.T) {
	chrome := chromeAvailable()
	if chrome == "" {
		t.Skip("Chrome or Chromium not found: skipping the Map view browser test")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "map.json"), forkMap(t), 0o644); err != nil {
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
	ctx, cancelT := context.WithTimeout(ctx, 60*time.Second)
	defer cancelT()

	placed := func() string {
		t.Helper()
		s, err := chromedp.Run(ctx, chromedp.Evaluate[string](`[...document.querySelectorAll('#placed .tag')].map(e => e.textContent).sort().join(',')`))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	open := func() {
		t.Helper()
		if err := chromedp.Do(ctx,
			chromedp.Navigate("about:blank"),
			chromedp.Navigate("http://"+ln.Addr().String()+"/#token=tok"),
			chromedp.WaitVisible(`#placed-count`),
		); err != nil {
			t.Fatal(err)
		}
		if _, err := chromedp.Run(ctx, chromedp.Poll[bool](`document.getElementById('placed-count').textContent.includes('of 3')`)); err != nil {
			t.Fatal(err)
		}
		if err := chromedp.Do(ctx,
			chromedp.SendKeys(`#q`, "X"),
			chromedp.WaitVisible(`#results`),
			chromedp.Click(`//ul[@id="results"]//button[normalize-space(.)="X"]`),
			chromedp.WaitNotVisible(`#results`),
		); err != nil {
			t.Fatal(err)
		}
	}
	expand := func(follow string) {
		t.Helper()
		if err := chromedp.Do(ctx,
			chromedp.WaitVisible(`#follow-direction`),
			chromedp.SetValue(`#follow-direction`, follow),
			chromedp.SetValue(`#reveal-depth`, "2"),
			chromedp.Click(`#expand`),
		); err != nil {
			t.Fatal(err)
		}
	}

	for _, c := range []struct{ follow, want string }{
		{"users", "X"},       // nothing uses X
		{"providers", "L,X"}, // X uses L
		{"both", "L,X"},      // the union; Y is reached only by an undirected walk
	} {
		open()
		expand(c.follow)
		if got := placed(); got != c.want {
			t.Errorf("following %s from X to depth 2 placed %q, want %q", c.follow, got, c.want)
		}
		// The choice made for an expansion is still the selected one when the drawer is drawn again.
		got, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.getElementById('follow-direction').value`))
		if err != nil {
			t.Fatal(err)
		}
		if got != c.follow {
			t.Errorf("after expanding following %s, the Follow choice reads %q, want it kept", c.follow, got)
		}
	}
}
