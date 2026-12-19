package mapview

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestMapViewKeepsItsStateInTheURLInBrowser(t *testing.T) {
	chrome := chromeAvailable()
	if chrome == "" {
		t.Skip("Chrome or Chromium not found: skipping the Map view browser test")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "map.json"), chainMapWithComponent(t), 0o644); err != nil {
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

	base := "http://" + ln.Addr().String() + "/"
	eval := func(js string) string {
		t.Helper()
		v, err := chromedp.Run(ctx, chromedp.Evaluate[string](js))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	text := func(sel string) string {
		t.Helper()
		s, err := chromedp.Run(ctx, chromedp.Text(sel))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	// load opens target afresh; going through about:blank makes a hash-only change a real load.
	load := func(target string) {
		t.Helper()
		if err := chromedp.Do(ctx, chromedp.Navigate("about:blank"), chromedp.Navigate(target), chromedp.WaitVisible(`#placed-count`)); err != nil {
			t.Fatal(err)
		}
		if _, err := chromedp.Run(ctx, chromedp.Poll[bool](`document.getElementById('placed-count').textContent.includes('of 8')`)); err != nil {
			t.Fatal(err)
		}
	}
	setSelect := func(sel, value string) {
		t.Helper()
		if err := chromedp.Do(ctx, chromedp.SetValue(sel, value)); err != nil {
			t.Fatal(err)
		}
		eval(`(() => { const e = document.querySelector('` + sel + `'); e.dispatchEvent(new Event('input', {bubbles: true})); return ''; })()`)
	}

	load(base + "#token=tok")
	if err := chromedp.Do(ctx,
		chromedp.SendKeys(`#q`, "Unit 003"),
		chromedp.WaitVisible(`#results`),
		chromedp.Click(`//ul[@id="results"]//button[normalize-space(.)="Unit 003"]`),
		chromedp.WaitNotVisible(`#results`),
		chromedp.WaitVisible(`#expand`),
	); err != nil {
		t.Fatal(err)
	}
	setSelect(`#reveal-depth`, "2")
	setSelect(`#follow-direction`, "users")
	if err := chromedp.Do(ctx, chromedp.Click(`#expand`)); err != nil {
		t.Fatal(err)
	}
	setSelect(`#f-kind`, "Service")
	setSelect(`#theme`, "dark")
	if err := chromedp.Do(ctx, chromedp.Click(`//button[normalize-space(.)="Show Components"]`), chromedp.WaitVisible(`//button[normalize-space(.)="Hide Components"]`)); err != nil {
		t.Fatal(err)
	}
	// Data stores start hidden; turning them on is the edge-type change the URL must carry.
	toggleData := `(() => { const l = [...document.querySelectorAll('#legend label')].find((x) => x.textContent.includes('Data stores')); l.querySelector('input').click(); return ''; })()`
	dataChecked := `[...document.querySelectorAll('#legend label')].find((x) => x.textContent.includes('Data stores')).querySelector('input').checked ? 'on' : 'off'`
	eval(toggleData)
	if got := eval(dataChecked); got != "on" {
		t.Fatalf("Data stores before reload = %q, want on", got)
	}
	// Placing Unit 003 placed Units 002 to 004; following its users to depth two added Unit 001.
	if got := text(`#placed-count`); got != "4 of 8 Units placed" {
		t.Fatalf("before reload: %q, want Units 001 to 004 placed", got)
	}

	shared := eval(`location.href`)
	if strings.Contains(shared, "token") || strings.Contains(shared, "tok#") || strings.HasSuffix(shared, "=tok") {
		t.Errorf("the URL carries the session token: %s", shared)
	}
	if u, err := url.Parse(shared); err != nil || strings.Contains(u.Fragment, "tok") {
		t.Errorf("the URL fragment carries the session token: %s (%v)", shared, err)
	}

	load(shared)
	if got := text(`#placed-count`); got != "4 of 8 Units placed" {
		t.Errorf("after reload: %q, want 4 placed", got)
	}
	placed := text(`#placed`)
	for _, name := range []string{"Unit 001", "Unit 002", "Unit 003", "Unit 004"} {
		if !strings.Contains(placed, name) {
			t.Errorf("after reload the placed Units = %q, want %s", placed, name)
		}
	}
	if got := eval(`document.getElementById('cy').getAttribute('data-units')`); got != "4" {
		t.Errorf("drawn Units after reload = %s, want 4", got)
	}
	if got := eval(`document.getElementById('f-kind').value`); got != "Service" {
		t.Errorf("kind filter after reload = %q, want Service", got)
	}
	if got := eval(`document.getElementById('theme').value`); got != "dark" {
		t.Errorf("theme after reload = %q, want dark", got)
	}
	if got := eval(`document.documentElement.getAttribute('data-theme') || ''`); got != "dark" {
		t.Errorf("data-theme after reload = %q, want dark", got)
	}
	if got := eval(`document.getElementById('reveal-depth').value`); got != "2" {
		t.Errorf("reveal depth after reload = %q, want 2", got)
	}
	if got := eval(`document.getElementById('follow-direction').value`); got != "users" {
		t.Errorf("follow direction after reload = %q, want users", got)
	}
	if got := eval(`location.href`); strings.Contains(got, "token") {
		t.Errorf("the URL carries the session token after reload: %s", got)
	}
	// Expanded Components and the edge types come back too.
	if got := text(`#drawer`); !strings.Contains(got, "Hide Components") {
		t.Errorf("after reload the drawer = %q, want Unit 003 still expanded (Hide Components)", got)
	}
	if got := eval(`location.hash`); !strings.Contains(got, "expanded=") {
		t.Errorf("after reload the URL fragment = %q, want the expanded Unit kept", got)
	}
	if got := eval(dataChecked); got != "on" {
		t.Errorf("Data stores edge type after reload = %q, want on", got)
	}
	if got := eval(`document.querySelector('#legend label input').checked ? 'on' : 'off'`); got != "on" {
		t.Errorf("Calls edge type after reload = %q, want on", got)
	}

	// A URL naming a Unit the Map no longer has still loads, and ignores that Unit.
	load(base + "#placed=" + url.QueryEscape("acme-co/chain::u003") + "," + url.QueryEscape("acme-co/chain::gone") +
		"&selected=" + url.QueryEscape("acme-co/chain::gone") + "&impact=" + url.QueryEscape("acme-co/chain::gone") +
		"&expanded=" + url.QueryEscape("acme-co/chain::gone"))
	if got := text(`#placed-count`); got != "1 of 8 Units placed" {
		t.Errorf("with a missing Unit in the URL: %q, want only Unit 003 placed", got)
	}
	if got := eval(`document.getElementById('cy').getAttribute('data-units')`); got != "1" {
		t.Errorf("drawn Units with a missing Unit in the URL = %s, want 1", got)
	}
	if got := eval(`location.hash`); strings.Contains(got, "gone") {
		t.Errorf("the stale Unit stays in the URL fragment: %q, want it removed", got)
	}
	if got := eval(`location.hash`); !strings.Contains(got, "u003") {
		t.Errorf("the URL fragment = %q, want the surviving Unit kept", got)
	}

	// Invalid values in the fragment fall back to the defaults, and the URL is rewritten without them.
	load(base + "#dir=x&theme=x&depth=9&kind=Nope")
	if err := chromedp.Do(ctx, // the direction and depth controls live in the drawer of a selected Unit
		chromedp.SendKeys(`#q`, "Unit 003"),
		chromedp.WaitVisible(`#results`),
		chromedp.Click(`//ul[@id="results"]//button[normalize-space(.)="Unit 003"]`),
		chromedp.WaitVisible(`#reveal-depth`),
	); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ sel, want string }{
		{`#follow-direction`, "both"}, {`#theme`, ""}, {`#reveal-depth`, "1"}, {`#f-kind`, ""},
	} {
		if got := eval(`document.querySelector('` + c.sel + `').value`); got != c.want {
			t.Errorf("%s with an invalid fragment = %q, want %q", c.sel, got, c.want)
		}
	}
	if got := eval(`document.documentElement.getAttribute('data-theme') || ''`); got != "" {
		t.Errorf("data-theme with an invalid fragment = %q, want none", got)
	}
	if got := eval(`location.hash`); strings.Contains(got, "Nope") || strings.Contains(got, "theme=x") || strings.Contains(got, "depth=9") || strings.Contains(got, "dir=x") {
		t.Errorf("the invalid values stay in the URL fragment: %q", got)
	}
}

// chainMapWithComponent is chainMap with one Component on Unit 003, so the view has something to expand.
func chainMapWithComponent(t *testing.T) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(chainMap(t, 7), &m); err != nil {
		t.Fatal(err)
	}
	for _, u := range m["units"].([]any) {
		unit := u.(map[string]any)
		if unit["key"] == "acme-co/chain::u003" {
			unit["components"] = []map[string]any{{"key": "acme-co/chain::u003#c1", "displayName": "Component 1"}}
		}
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
