package anthropic_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/adapters/anthropic"
	"github.com/rcmendes/atlas/internal/retry"
)

func TestProfileCallsMessagesAPIAndUnfencesJSON(t *testing.T) {
	var gotKey, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-api-key")
		b := new(strings.Builder)
		buf := make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		b.Write(buf[:n])
		gotBody = b.String()
		w.Write([]byte("{\"content\":[{\"type\":\"text\",\"text\":\"```json\\n{\\\"purpose\\\":\\\"p\\\"}\\n```\"}]}"))
	}))
	defer srv.Close()
	p, err := anthropic.Of("some-model", "test-key", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	out, err := p.Profile(context.Background(), []byte(`{"key":"a/b"}`))
	if err != nil || string(out) != `{"purpose":"p"}` {
		t.Fatal(string(out), err)
	}
	// 16000 leaves room for adaptive thinking, which counts against max_tokens, before the profile JSON.
	if gotKey != "test-key" || !strings.Contains(gotBody, `"model":"some-model"`) || !strings.Contains(gotBody, `"max_tokens":16000`) || !strings.Contains(gotBody, "a/b") {
		t.Fatal(gotKey, gotBody)
	}
}

func TestProfileReportsHTTPErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	p, _ := anthropic.Of("m", "k", srv.URL)
	if _, err := p.Profile(context.Background(), []byte("{}")); err == nil {
		t.Fatal("expected error")
	}
}

func TestOfValidates(t *testing.T) {
	if _, err := anthropic.Of("", "k", ""); err == nil {
		t.Error("empty model accepted")
	}
	if _, err := anthropic.Of("m", "", ""); err == nil {
		t.Error("empty key accepted")
	}
}

// replyWithStatus serves status (and a Retry-After header when retryAfter is not empty) for every request.
func replyWithStatus(t *testing.T, status int, retryAfter string) anthropic.Provider {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if retryAfter != "" {
			w.Header().Set("Retry-After", retryAfter)
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	p, err := anthropic.Of("m", "k", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestProfileReports429WithRetryAfterAsRetryableFailureAskingForThatDelay(t *testing.T) {
	p := replyWithStatus(t, 429, "7")
	_, err := p.Profile(context.Background(), []byte("{}"))
	if !retry.IsRetryable(err) {
		t.Fatalf("Profile on 429: retryable = false, want true (err %v)", err)
	}
	if after, ok := retry.After(err); !ok || after != 7*time.Second {
		t.Errorf("Profile on 429 with Retry-After 7: After = %v, %v, want 7s, true", after, ok)
	}
}

func TestProfileReportsTransientStatusesAsRetryableAndOtherClientErrorsAsPermanent(t *testing.T) {
	for status, want := range map[int]bool{500: true, 502: true, 503: true, 529: true, 408: false, 400: false, 401: false, 403: false, 404: false} {
		p := replyWithStatus(t, status, "")
		_, err := p.Profile(context.Background(), []byte("{}"))
		if got := retry.IsRetryable(err); err == nil || got != want {
			t.Errorf("Profile on %d: retryable = %v (err %v), want %v", status, got, err, want)
		}
	}
}

func TestProfileReportsConnectionErrorsAsRetryable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	p, err := anthropic.Of("m", "k", srv.URL)
	if err != nil {
		t.Fatalf("anthropic.Of: %v", err)
	}
	srv.Close()
	_, err = p.Profile(context.Background(), []byte("{}"))
	if !retry.IsRetryable(err) {
		t.Errorf("Profile on a refused connection: retryable = false, want true (err %v)", err)
	}
}

func TestProfileDoesNotRetryACancelledRequest(t *testing.T) {
	p := replyWithStatus(t, 200, "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := p.Profile(ctx, []byte("{}"))
	if err == nil || retry.IsRetryable(err) {
		t.Errorf("Profile on a cancelled context: err %v, want a permanent error", err)
	}
}
