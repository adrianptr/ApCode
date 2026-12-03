package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aptecstudio/apcode/internal/llm"
	"github.com/aptecstudio/apcode/internal/settings"
)

// TestAgentWithTheHTTPBackend runs a conversation through the real backend,
// against a service that is a test server: the answer streams into the panel,
// and a tool that the model asks for shows as a block.
func TestAgentWithTheHTTPBackend(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		data := func(s string) { fmt.Fprintf(w, "data: %s\n\n", s) }
		if requests.Add(1) == 1 {
			data(`{"choices":[{"delta":{"content":"Looking. "}}]}`)
			data(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"list_dir","arguments":"{}"}}]}}]}`)
			data(`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`)
		} else {
			data(`{"choices":[{"delta":{"content":"There is a README."}}]}`)
			data(`{"choices":[{"delta":{},"finish_reason":"stop"}]}`)
		}
		data("[DONE]")
	}))
	defer server.Close()

	t.Cleanup(llm.Register())
	h := start(t)
	h.set(func(g *settings.Global) {
		g.Agents = settings.Agents{Default: "web", Profiles: []settings.Profile{{
			Name: "web", Backend: settings.BackendHTTP, Protocol: settings.ProtocolOpenAI, Model: "m",
			Endpoint: server.URL, OnLimit: settings.LimitStop, Permissions: settings.DefaultPermissions(),
		}}}
	})
	h.press("alt+shift+up", "alt+shift+up", "alt+shift+up", "alt+shift+up", "alt+shift+up", "alt+shift+up")
	h.press("f4")
	h.expect("web (ready)")
	h.typeText("what is here?")
	h.press("enter")

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(h.text(), "There is a README.") {
		h.a.flush()
		h.draw()
		time.Sleep(5 * time.Millisecond)
	}
	h.a.flush()
	h.draw()
	h.expect("Looking.", "list . (done)", "There is a README.", "web (ready)")
}
