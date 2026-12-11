package anthropic_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/anthropic"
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
