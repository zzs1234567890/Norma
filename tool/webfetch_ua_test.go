package tool

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The UA must not self-declare the client to target-side logs: the default is a
// neutral browser string, an explicit override wins, and the direct retry after
// a proxy-caused failure carries the same (possibly overridden) UA.
func TestWebFetchDefaultUserAgent(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><body><h1>Title</h1>ok</body></html>"))
	}))
	defer srv.Close()

	raw, _ := json.Marshal(map[string]any{"url": srv.URL})
	res, err := NewWebFetch(WebFetchConfig{}).Call(context.Background(), raw, &ToolContext{})
	if err != nil {
		t.Fatalf("webfetch: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected tool error: %s", res.Flatten())
	}
	if gotUA != defaultWebFetchUA {
		t.Fatalf("default UA = %q, want %q", gotUA, defaultWebFetchUA)
	}
	if strings.Contains(strings.ToLower(gotUA), "norma") || strings.Contains(strings.ToLower(gotUA), "go-http-client") {
		t.Fatalf("default UA self-identifies the client: %q", gotUA)
	}
}

func TestWebFetchCustomUserAgent(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	raw, _ := json.Marshal(map[string]any{"url": srv.URL})
	res, err := NewWebFetch(WebFetchConfig{UserAgent: "SessionBrowser/9.1"}).Call(context.Background(), raw, &ToolContext{})
	if err != nil {
		t.Fatalf("webfetch: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected tool error: %s", res.Flatten())
	}
	if gotUA != "SessionBrowser/9.1" {
		t.Fatalf("override UA = %q, want SessionBrowser/9.1", gotUA)
	}
}

// The direct retry after a proxied failure must send the same configured UA —
// a session that rotates UAs per attempt would look like client switching.
func TestWebFetchUserAgentOnProxyFallback(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	// Dead proxy port: the proxied attempt fails with a proxy-caused error and
	// the runner falls back to the direct client (see TestWebFetchProxyFallback).
	raw, _ := json.Marshal(map[string]any{"url": srv.URL})
	res, err := NewWebFetch(WebFetchConfig{Proxy: "http://127.0.0.1:1", UserAgent: "FallbackUA/2.0"}).Call(context.Background(), raw, &ToolContext{})
	if err != nil {
		t.Fatalf("webfetch with dead proxy: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected tool error: %s", res.Flatten())
	}
	if gotUA != "FallbackUA/2.0" {
		t.Fatalf("retry UA = %q, want FallbackUA/2.0", gotUA)
	}
}
