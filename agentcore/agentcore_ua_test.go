package agentcore

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/permission"
	"github.com/Autumn-27/norma/tool"
)

// The Options.WebFetchUserAgent passthrough must reach the wire: a full session
// run whose first turn calls WebFetch against an echo server. Covers both the
// default (neutral browser string) and an explicit override, so a session can
// keep one de-identified UA without the library identifier leaking through.
func testWebFetchUAThroughSession(t *testing.T, override string) string {
	t.Helper()

	var gotUA atomic.Value
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA.Store(r.Header.Get("User-Agent"))
		w.Write([]byte("<html><body><h1>Title</h1>ok</body></html>"))
	}))
	defer target.Close()

	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			w.Write([]byte(sse(
				`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"tu1","name":"WebFetch"}}`, ``,
				`data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"url\":\"`+target.URL+`\"}"}}`, ``,
				`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"}}`, ``,
				`data: {"type":"message_stop"}`, ``,
			)))
			return
		}
		w.Write([]byte(sse(
			`data: {"type":"content_block_start","index":0,"content_block":{"type":"text"}}`, ``,
			`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"fetched."}}`, ``,
			`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}`, ``,
			`data: {"type":"message_stop"}`, ``,
		)))
	}))
	defer srv.Close()

	prov, err := llm.NewProvider(llm.Config{Format: llm.FormatAnthropic, BaseURL: srv.URL, APIKey: "k", Model: "m"})
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	opts := Options{
		Provider:          prov,
		SystemPrompt:      []string{"hi"},
		PermissionMode:    permission.ModeBypass,
		EnableWebFetch:    true,
		WebFetchProxy:     "", // direct
		WebFetchUserAgent: override,
	}
	if _, err := Run(context.Background(), opts, "fetch the page"); err != nil {
		t.Fatalf("run: %v", err)
	}
	ua, _ := gotUA.Load().(string)
	if ua == "" {
		t.Fatalf("echo server never saw a request")
	}
	return ua
}

func TestWebFetchUserAgentPassthroughDefault(t *testing.T) {
	ua := testWebFetchUAThroughSession(t, "")
	if ua != tool.DefaultWebFetchUA() {
		t.Fatalf("default session UA = %q, want %q", ua, tool.DefaultWebFetchUA())
	}
}

func TestWebFetchUserAgentPassthroughOverride(t *testing.T) {
	ua := testWebFetchUAThroughSession(t, "SessBrowser/7.7")
	if ua != "SessBrowser/7.7" {
		t.Fatalf("session UA = %q, want SessBrowser/7.7", ua)
	}
}
