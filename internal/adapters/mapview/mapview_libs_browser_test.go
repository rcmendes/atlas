package mapview

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// libsMap is a Map with one Unit whose External libraries mix Maven coordinates and plain names.
func libsMap(t *testing.T) []byte {
	t.Helper()
	libs := []map[string]any{
		{"name": "org.springframework:spring-core", "pin": "6.1.0"},
		{"name": "org.springframework:spring-web"},
		{"name": "com.google.guava:guava", "pin": "33.0"},
		{"name": "org.example:artifact:1.2"},
		{"name": "lodash", "pin": "4.17"},
		{"name": "left-pad"},
	}
	raw, err := json.Marshal(map[string]any{
		"repositories": []map[string]any{{"name": "acme-co/libs"}},
		"units": []map[string]any{{
			"key": "acme-co/libs::app", "displayName": "Libs App", "kind": "Service",
			"repository": "acme-co/libs", "path": "app", "externalLibraries": libs,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestExternalLibrariesGroupedByMavenGroupInBrowser(t *testing.T) {
	chrome := chromeAvailable()
	if chrome == "" {
		t.Skip("Chrome or Chromium not found: skipping the Map view browser test")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "map.json"), libsMap(t), 0o644); err != nil {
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
	t.Cleanup(func() {
		if err := srv.Close(); err != nil {
			t.Errorf("close server: %v", err)
		}
	})

	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(),
		append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(chrome))...)
	defer cancelAlloc()
	ctx, cancel := chromedp.NewContext(alloc)
	defer cancel()
	if err := chromedp.Do(ctx, chromedp.Navigate("about:blank")); err != nil {
		t.Fatal(err)
	}
	ctx, cancelT := context.WithTimeout(ctx, 30*time.Second)
	defer cancelT()

	if err := chromedp.Do(ctx,
		chromedp.Navigate("http://"+ln.Addr().String()+"/#token=tok"),
		chromedp.WaitVisible(`#tab-index`),
		chromedp.Click(`#tab-index`),
		chromedp.WaitVisible(`#units tbody tr`),
		chromedp.Click(`//td[contains(.,"Libs App")]`),
		chromedp.WaitVisible(`#drawer`),
	); err != nil {
		t.Fatal(err)
	}
	type probe struct {
		Groups    map[string][]string `json:"groups"`
		Collapsed bool                `json:"collapsed"`
		Count     int                 `json:"count"`
		Ungrouped []string            `json:"ungrouped"`
	}
	const js = `(() => {
	  const d = document.getElementById('drawer');
	  const groups = {};
	  for (const g of d.querySelectorAll('details.lib-group')) groups[g.querySelector('.lib-group-name').textContent] = [...g.querySelectorAll('li')].map(li => li.textContent);
	  const all = [...d.querySelectorAll('details.lib-group')];
	  return {groups, count: all.length, collapsed: all.length > 0 && all.every(g => !g.open), ungrouped: [...d.querySelectorAll('.lib-ungrouped li')].map(li => li.textContent)};
	})()`
	got, err := chromedp.Run(ctx, chromedp.Evaluate[probe](js))
	if err != nil {
		t.Fatal(err)
	}
	wantGroups := map[string][]string{
		"org.springframework": {"spring-core @ 6.1.0", "spring-web"},
		"com.google.guava":    {"guava @ 33.0"},
		"org.example":         {"artifact:1.2"},
	}
	if !reflect.DeepEqual(got.Groups, wantGroups) {
		t.Errorf("groups = %v, want %v", got.Groups, wantGroups)
	}
	if got.Count != len(wantGroups) || !got.Collapsed {
		t.Errorf("all %d group headings should be collapsible and start collapsed (count %d, collapsed %v)", len(wantGroups), got.Count, got.Collapsed)
	}
	if want := []string{"lodash @ 4.17", "left-pad"}; !reflect.DeepEqual(got.Ungrouped, want) {
		t.Errorf("ungrouped = %v, want %v", got.Ungrouped, want)
	}
}
