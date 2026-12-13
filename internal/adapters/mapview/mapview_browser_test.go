package mapview

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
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
		chromedp.WaitVisible(`#tab-index`),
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
