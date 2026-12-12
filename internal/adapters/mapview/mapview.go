// Package mapview serves the read-only Map view: a page that draws the Map in a Map home.
// It reads map.json and sends it as is; the page holds the rules for drawing it (ADR-0009).
package mapview

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

//go:embed assets
var assets embed.FS

// Options says what to serve and how.
type Options struct {
	Dir   string // Workspace folder holding map.json
	Port  int    // 0 picks a free port
	Token string // per-run secret; generated when empty
	// Open is called with the page URL once the server listens; nil opens nothing.
	Open func(url string)
}

// Serve listens on 127.0.0.1 until ctx is cancelled, printing the URL on out.
func Serve(ctx context.Context, o Options, out io.Writer) error {
	if o.Token == "" {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		o.Token = hex.EncodeToString(b)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(o.Port)))
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: Handler(o.Dir, o.Token, ln.Addr().(*net.TCPAddr).Port), ReadHeaderTimeout: 5 * time.Second}
	// The token rides in the fragment so it never reaches a request line, a log or a Referer.
	page := fmt.Sprintf("http://%s/#token=%s", ln.Addr(), o.Token)
	fmt.Fprintf(out, "Map view: %s\nPress Ctrl-C to stop.\n", page)
	if o.Open != nil {
		o.Open(page)
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Handler serves the page and its snapshot. port is the one the Host check expects.
func Handler(dir, token string, port int) http.Handler {
	static, _ := fs.Sub(assets, "assets")
	files := http.FileServerFS(static)
	mux := http.NewServeMux()
	mux.Handle("GET /", files)
	mux.HandleFunc("GET /api/snapshot", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Atlas-Token")), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		snapshot(w, r, dir)
	})
	return guard(port, mux)
}

// guard rejects requests whose Host or Origin is not this server, which stops DNS rebinding and other sites' pages.
func guard(port int, next http.Handler) http.Handler {
	local := map[string]bool{}
	for _, h := range []string{"127.0.0.1", "localhost"} {
		local[net.JoinHostPort(h, strconv.Itoa(port))] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !local[r.Host] {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			if u, err := url.Parse(o); err != nil || !local[u.Host] {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

type workspaceInfo struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// snapshot sends map.json inside an envelope naming the Workspace; the ETag saves the transfer when nothing changed.
func snapshot(w http.ResponseWriter, r *http.Request, dir string) {
	path := filepath.Join(dir, "map.json")
	st, err := os.Stat(path)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no Map here: run atlas scan first"})
		return
	}
	etag := fmt.Sprintf(`"%x-%x"`, st.ModTime().UnixNano(), st.Size())
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil || !json.Valid(raw) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "map.json cannot be read"})
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Workspace workspaceInfo   `json:"workspace"`
		Map       json.RawMessage `json:"map"`
	}{workspaceInfo{Name: workspaceName(dir), Path: dir}, raw})
}

// workspaceName is the folder's name, or the host Repository's for an in-Repository Map's ".atlas".
func workspaceName(dir string) string {
	if base := filepath.Base(dir); base != ".atlas" {
		return base
	}
	return filepath.Base(filepath.Dir(dir))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
