package mapview

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newServer(t *testing.T, withMap bool) (http.Handler, string) {
	t.Helper()
	dir := t.TempDir()
	if withMap {
		if err := os.WriteFile(filepath.Join(dir, "map.json"), []byte(`{"units":[{"key":"o/r","displayName":"r"}]}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Handler(dir, "tok", 8080), dir
}

func get(h http.Handler, path string, mut func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	r.Host = "127.0.0.1:8080"
	if mut != nil {
		mut(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func withToken(r *http.Request) { r.Header.Set("X-Atlas-Token", "tok") }

func TestSnapshotNeedsTokenAndLocalHostAndOrigin(t *testing.T) {
	h, _ := newServer(t, true)
	for name, tc := range map[string]struct {
		mut  func(*http.Request)
		want int
	}{
		"ok":             {withToken, 200},
		"no token":       {nil, 401},
		"wrong token":    {func(r *http.Request) { r.Header.Set("X-Atlas-Token", "no") }, 401},
		"foreign host":   {func(r *http.Request) { withToken(r); r.Host = "evil.test:8080" }, 403},
		"other port":     {func(r *http.Request) { withToken(r); r.Host = "127.0.0.1:9" }, 403},
		"foreign origin": {func(r *http.Request) { withToken(r); r.Header.Set("Origin", "https://evil.test") }, 403},
		"local origin":   {func(r *http.Request) { withToken(r); r.Header.Set("Origin", "http://localhost:8080") }, 200},
	} {
		if got := get(h, "/api/snapshot", tc.mut).Code; got != tc.want {
			t.Errorf("%s: status %d, want %d", name, got, tc.want)
		}
	}
}

func TestSnapshotEnvelopeAndETag(t *testing.T) {
	h, dir := newServer(t, true)
	w := get(h, "/api/snapshot", withToken)
	if !strings.Contains(w.Body.String(), `"map":{"units"`) || !strings.Contains(w.Body.String(), `"name":"`+filepath.Base(dir)+`"`) {
		t.Fatalf("envelope: %s", w.Body)
	}
	etag := w.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}
	if got := get(h, "/api/snapshot", func(r *http.Request) { withToken(r); r.Header.Set("If-None-Match", etag) }).Code; got != 304 {
		t.Errorf("unchanged Map: status %d, want 304", got)
	}
}

func TestSnapshotWithoutMapIsNotFound(t *testing.T) {
	h, _ := newServer(t, false)
	if got := get(h, "/api/snapshot", withToken).Code; got != 404 {
		t.Errorf("status %d, want 404", got)
	}
}

func TestPageIsServedWithStrictCSP(t *testing.T) {
	h, _ := newServer(t, true)
	for _, p := range []string{"/", "/app.js", "/app.css", "/vendor/cytoscape.min.js", "/vendor/cytoscape-fcose.js"} {
		w := get(h, p, nil)
		if w.Code != 200 {
			t.Errorf("%s: status %d", p, w.Code)
		}
		if !strings.HasPrefix(w.Header().Get("Content-Security-Policy"), "default-src 'self'") {
			t.Errorf("%s: CSP %q", p, w.Header().Get("Content-Security-Policy"))
		}
	}
	if strings.Contains(get(h, "/", nil).Body.String(), "<script>") {
		t.Error("index.html has an inline script")
	}
}

func TestWorkspaceNameOfInRepositoryMap(t *testing.T) {
	if got := workspaceName("/code/shop/.atlas"); got != "shop" {
		t.Errorf("got %q, want shop", got)
	}
}
