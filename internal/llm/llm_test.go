package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aptecstudio/apcode/internal/agent"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/tools"
)

func TestReadSSE(t *testing.T) {
	input := ": keep-alive\n\nevent: a\ndata: one\ndata: two\n\r\ndata: three\n\nevent: last\n"
	var got []sseEvent
	err := readSSE(strings.NewReader(input), func(e sseEvent) error {
		got = append(got, e)
		return nil
	})
	want := []sseEvent{{"a", "one\ntwo"}, {"", "three"}, {"last", ""}}
	if err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, %v", got, err)
	}
}

// service is a fake web service that answers each request with the next
// function, and keeps the requests.
type service struct {
	*httptest.Server
	mu       sync.Mutex
	requests []map[string]any
	headers  []http.Header
	answers  []func(w http.ResponseWriter, r *http.Request)
	paths    []string
}

func newService(t *testing.T, answers ...func(w http.ResponseWriter, r *http.Request)) *service {
	t.Helper()
	s := &service{answers: answers}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var body map[string]any
		json.Unmarshal(data, &body)
		s.mu.Lock()
		n := len(s.requests)
		s.requests = append(s.requests, body)
		s.headers = append(s.headers, r.Header.Clone())
		s.paths = append(s.paths, r.URL.Path)
		var answer func(http.ResponseWriter, *http.Request)
		if n < len(s.answers) {
			answer = s.answers[n]
		} else {
			answer = s.answers[len(s.answers)-1]
		}
		s.mu.Unlock()
		answer(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *service) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.requests)
}

// sse writes events of a stream.
func sse(w http.ResponseWriter, events ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, e := range events {
		fmt.Fprintf(w, "data: %s\n\n", e)
	}
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

func jsonOf(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func failWith(status int, body string, header map[string]string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		for k, v := range header {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		io.WriteString(w, body)
	}
}

// Answers of the Messages API.
func anthropicText(parts ...string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		events := []string{`{"type":"message_start"}`, `{"type":"content_block_start","index":0,"content_block":{"type":"text"}}`}
		for _, p := range parts {
			events = append(events, jsonOf(map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": p}}))
		}
		events = append(events, `{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"}}`, `{"type":"message_stop"}`)
		sse(w, events...)
	}
}

func anthropicTool(text, id, name, args string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		half := len(args) / 2
		sse(w,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text"}}`,
			jsonOf(map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": text}}),
			`{"type":"content_block_stop","index":0}`,
			jsonOf(map[string]any{"type": "content_block_start", "index": 1, "content_block": map[string]any{"type": "tool_use", "id": id, "name": name}}),
			jsonOf(map[string]any{"type": "content_block_delta", "index": 1, "delta": map[string]any{"type": "input_json_delta", "partial_json": args[:half]}}),
			jsonOf(map[string]any{"type": "content_block_delta", "index": 1, "delta": map[string]any{"type": "input_json_delta", "partial_json": args[half:]}}),
			`{"type":"content_block_stop","index":1}`,
			`{"type":"message_delta","delta":{"stop_reason":"tool_use"}}`)
	}
}

// Answers of Chat Completions.
func openaiText(parts ...string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		var events []string
		for _, p := range parts {
			events = append(events, jsonOf(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": p}}}}))
		}
		events = append(events, `{"choices":[{"delta":{},"finish_reason":"stop"}]}`, "[DONE]")
		sse(w, events...)
	}
}

func openaiTool(text, id, name, args string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		half := len(args) / 2
		tc := func(fields map[string]any) string {
			return jsonOf(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{fields}}}}})
		}
		sse(w,
			jsonOf(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": text}}}}),
			tc(map[string]any{"index": 0, "id": id, "function": map[string]any{"name": name, "arguments": args[:half]}}),
			tc(map[string]any{"index": 0, "function": map[string]any{"arguments": args[half:]}}),
			`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`, "[DONE]")
	}
}

// fixture holds an agent of one protocol, driven by a test.
type fixture struct {
	t    *testing.T
	b    agent.Agent
	svc  *service
	root string
	turn int
}

func newFixture(t *testing.T, protocol string, mutate func(*settings.Profile), answers ...func(http.ResponseWriter, *http.Request)) *fixture {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("hello file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := tools.New(tools.Config{Root: root, Permissions: settings.Permissions{
		Read: settings.Allow, Write: settings.Deny, Run: settings.Deny, Outside: settings.Deny,
	}})
	if err != nil {
		t.Fatal(err)
	}
	svc := newService(t, answers...)
	p := settings.Profile{
		Name: "t", Backend: settings.BackendHTTP, Protocol: protocol, Model: "a-model", Endpoint: svc.URL,
		OnLimit: settings.LimitStop, Permissions: settings.DefaultPermissions(),
	}
	if mutate != nil {
		mutate(&p)
	}
	b, err := New(p, agent.Env{Tools: set, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Stop)
	return &fixture{t: t, b: b, svc: svc, root: root}
}

// ask sends a message, and collects the events of the turn until its end.
func (f *fixture) ask(text string) (answer string, notes []string, last agent.Event) {
	f.t.Helper()
	f.turn++
	if err := f.b.Send(f.turn, text); err != nil {
		f.t.Fatal(err)
	}
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev := <-f.b.Events():
			if ev.Turn != f.turn && ev.Kind != agent.Info {
				f.t.Fatalf("event of turn %d", ev.Turn)
			}
			switch ev.Kind {
			case agent.Text:
				answer += ev.Text
			case agent.Info:
				notes = append(notes, ev.Text)
			case agent.Done:
				return answer, notes, ev
			case agent.Error:
				return answer, notes, ev
			}
		case <-timeout:
			f.t.Fatal("the turn did not end")
		}
	}
}

func TestStreamAndToolLoop(t *testing.T) {
	t.Setenv("APCODE_LLM_TEST_KEY", "the-key")
	for _, protocol := range []string{settings.ProtocolAnthropic, settings.ProtocolOpenAI} {
		t.Run(protocol, func(t *testing.T) {
			var first, second func(http.ResponseWriter, *http.Request)
			if protocol == settings.ProtocolAnthropic {
				first = anthropicTool("Let me look. ", "tool-1", "read_file", `{"path": "a.txt"}`)
				second = anthropicText("The file ", "says hello.")
			} else {
				first = openaiTool("Let me look. ", "tool-1", "read_file", `{"path": "a.txt"}`)
				second = openaiText("The file ", "says hello.")
			}
			f := newFixture(t, protocol, func(p *settings.Profile) {
				p.CredentialsEnv = "APCODE_LLM_TEST_KEY"
				p.SystemPrompt = "Be brief."
			}, first, second)

			answer, _, last := f.ask("what is in a.txt?")
			if last.Kind != agent.Done || answer != "Let me look. The file says hello." {
				t.Fatalf("answer %q, last %+v", answer, last)
			}
			if f.svc.count() != 2 {
				t.Fatalf("requests %d", f.svc.count())
			}

			// The key goes in the header of the protocol, never in the body.
			h := f.svc.headers[0]
			if protocol == settings.ProtocolAnthropic {
				if h.Get("X-Api-Key") != "the-key" || h.Get("Anthropic-Version") == "" || f.svc.paths[0] != "/v1/messages" {
					t.Errorf("headers %v, path %s", h, f.svc.paths[0])
				}
			} else if h.Get("Authorization") != "Bearer the-key" || f.svc.paths[0] != "/chat/completions" {
				t.Errorf("headers %v, path %s", h, f.svc.paths[0])
			}
			body := jsonOf(f.svc.requests[0])
			if strings.Contains(body, "the-key") || !strings.Contains(body, `"stream":true`) ||
				!strings.Contains(body, "a-model") || !strings.Contains(body, "Be brief.") || !strings.Contains(body, "read_file") {
				t.Errorf("body %s", body)
			}
			// Tools that the permissions deny are not offered.
			if strings.Contains(body, "write_file") || strings.Contains(body, "run_command") {
				t.Errorf("body offers denied tools: %s", body)
			}
			// The second request carries the call and its result.
			again := jsonOf(f.svc.requests[1])
			for _, want := range []string{"tool-1", "hello file", "Let me look."} {
				if !strings.Contains(again, want) {
					t.Errorf("second request lacks %q: %s", want, again)
				}
			}

			// The history goes on in the next turn.
			f.svc.answers = []func(http.ResponseWriter, *http.Request){second}
			f.ask("thanks")
			third := jsonOf(f.svc.requests[2])
			if !strings.Contains(third, "what is in a.txt?") || !strings.Contains(third, "thanks") {
				t.Errorf("third request %s", third)
			}
		})
	}
}

func TestToolErrorGoesToTheModel(t *testing.T) {
	f := newFixture(t, settings.ProtocolAnthropic, nil,
		anthropicTool("", "t1", "write_file", `{"path": "x", "content": "y"}`), anthropicText("ok"))
	if _, _, last := f.ask("write"); last.Kind != agent.Done {
		t.Fatalf("last %+v", last)
	}
	if again := jsonOf(f.svc.requests[1]); !strings.Contains(again, `"is_error":true`) || !strings.Contains(again, "permissions") {
		t.Errorf("second request %s", again)
	}
}

func TestStartingHistory(t *testing.T) {
	svc := newService(t, openaiText("fine"))
	p := settings.Profile{Backend: settings.BackendHTTP, Protocol: settings.ProtocolOpenAI, Model: "m", Endpoint: svc.URL}
	b, err := New(p, agent.Env{History: []agent.Message{
		{Role: agent.User, Text: "earlier question"}, {Role: agent.Assistant, Text: "earlier answer"}, {Role: agent.Note, Text: "a note"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	f := &fixture{t: t, b: b, svc: svc}
	f.ask("next")
	body := jsonOf(svc.requests[0])
	if !strings.Contains(body, "earlier question") || !strings.Contains(body, "earlier answer") || strings.Contains(body, "a note") {
		t.Errorf("body %s", body)
	}
}

// noSleep replaces the wait, and records it.
func noSleep(t *testing.T) *[]time.Duration {
	t.Helper()
	var waits []time.Duration
	old := sleep
	sleep = func(ctx context.Context, d time.Duration) error {
		waits = append(waits, d)
		return ctx.Err()
	}
	t.Cleanup(func() { sleep = old })
	return &waits
}

func TestRetries(t *testing.T) {
	waits := noSleep(t)
	f := newFixture(t, settings.ProtocolOpenAI, nil,
		failWith(500, `{"error":{"message":"hiccup"}}`, nil),
		failWith(429, `{"error":{"message":"slow down"}}`, map[string]string{"Retry-After": "7"}),
		openaiText("done at last"))
	answer, _, last := f.ask("go")
	if last.Kind != agent.Done || answer != "done at last" || f.svc.count() != 3 {
		t.Fatalf("answer %q, last %+v, requests %d", answer, last, f.svc.count())
	}
	if len(*waits) != 2 || (*waits)[0] != time.Second || (*waits)[1] != 7*time.Second {
		t.Errorf("waits %v", *waits)
	}

	// After the retries, the failure is told, with what the service said.
	f = newFixture(t, settings.ProtocolOpenAI, nil, failWith(503, `{"error":{"message":"down for repairs"}}`, nil))
	_, _, last = f.ask("go")
	if last.Kind != agent.Error || !strings.Contains(last.Err.Error(), "503") || !strings.Contains(last.Err.Error(), "down for repairs") || f.svc.count() != 3 {
		t.Errorf("last %+v, requests %d", last, f.svc.count())
	}
	// A failure that cannot pass is not retried.
	f = newFixture(t, settings.ProtocolAnthropic, nil, failWith(400, `{"type":"error","error":{"type":"invalid_request_error","message":"bad model"}}`, nil))
	_, _, last = f.ask("go")
	if last.Kind != agent.Error || !strings.Contains(last.Err.Error(), "bad model") || f.svc.count() != 1 {
		t.Errorf("last %+v, requests %d", last, f.svc.count())
	}
}

func TestUsageLimit(t *testing.T) {
	waits := noSleep(t)
	limit := failWith(429, `{"error":{"message":"limit"}}`, map[string]string{"Retry-After": "7200"})

	// Stop: the user is told when it resets.
	f := newFixture(t, settings.ProtocolOpenAI, nil, limit)
	_, _, last := f.ask("go")
	if last.Kind != agent.Error || !strings.Contains(last.Err.Error(), "usage limit was reached") || f.svc.count() != 1 || len(*waits) != 0 {
		t.Errorf("last %+v, requests %d, waits %v", last, f.svc.count(), *waits)
	}

	// Wait: the agent waits for the reset, says so, and goes on with the same turn.
	f = newFixture(t, settings.ProtocolOpenAI, func(p *settings.Profile) { p.OnLimit = settings.LimitWait }, limit, openaiText("back again"))
	answer, notes, last := f.ask("go")
	if last.Kind != agent.Done || answer != "back again" || f.svc.count() != 2 {
		t.Fatalf("answer %q, last %+v, requests %d", answer, last, f.svc.count())
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "Waiting until") || len(*waits) != 1 || (*waits)[0] < 2*time.Hour {
		t.Errorf("notes %v, waits %v", notes, *waits)
	}
	// The anthropic headers tell the reset too.
	reset := time.Now().Add(3 * time.Hour).UTC().Format(time.RFC3339)
	if got := resetWait(http.Header{"Anthropic-Ratelimit-Tokens-Reset": {reset}}, time.Now()); got < 2*time.Hour+50*time.Minute {
		t.Errorf("reset wait %v", got)
	}
	if got := resetWait(http.Header{"X-Ratelimit-Reset-Tokens": {"6m0s"}}, time.Now()); got != 6*time.Minute {
		t.Errorf("reset wait %v", got)
	}
}

func TestCancelAndStop(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{}, 4)
	hang := func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}
	f := newFixture(t, settings.ProtocolOpenAI, nil, hang, openaiText("second"))
	defer close(release)
	if err := f.b.Send(1, "first"); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := f.b.Send(2, "again"); err == nil {
		t.Error("a message was sent while answering")
	}
	f.b.Cancel()
	// A cancelled turn says nothing; the agent is free soon after.
	deadline := time.Now().Add(5 * time.Second)
	for {
		f.turn = 2
		if err := f.b.Send(3, "after"); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("still busy: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.turn = 2
	for ev := range f.b.Events() {
		if ev.Kind == agent.Error {
			t.Fatalf("an error after cancelling: %+v", ev)
		}
		if ev.Kind == agent.Done && ev.Turn == 3 {
			break
		}
	}
	f.b.Stop()
	if _, ok := <-f.b.Events(); ok {
		t.Error("the events did not close")
	}
	if err := f.b.Send(4, "dead"); err == nil {
		t.Error("a stopped agent took a message")
	}
}

func TestLimitsOfTheProfile(t *testing.T) {
	// Steps: the model keeps asking for tools.
	f := newFixture(t, settings.ProtocolOpenAI, func(p *settings.Profile) { p.Limits.MaxSteps = 2 },
		openaiTool("", "x", "list_dir", `{}`))
	_, _, last := f.ask("loop")
	if last.Kind != agent.Error || !strings.Contains(last.Err.Error(), "stopped after 2 steps") || f.svc.count() != 2 {
		t.Errorf("last %+v, requests %d", last, f.svc.count())
	}
	// Tokens: the limit is sent.
	f = newFixture(t, settings.ProtocolAnthropic, func(p *settings.Profile) { p.Limits.MaxTokens = 123 }, anthropicText("x"))
	f.ask("go")
	if got := f.svc.requests[0]["max_tokens"]; got != float64(123) {
		t.Errorf("max_tokens %v", got)
	}
	f = newFixture(t, settings.ProtocolAnthropic, nil, anthropicText("x"))
	f.ask("go")
	if got := f.svc.requests[0]["max_tokens"]; got != float64(defaultMaxTokens) {
		t.Errorf("max_tokens %v", got)
	}
	// Time: a turn that takes too long is stopped.
	hang := func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
	f = newFixture(t, settings.ProtocolOpenAI, func(p *settings.Profile) { p.Limits.TimeoutSeconds = 1 }, hang)
	_, _, last = f.ask("slow")
	if last.Kind != agent.Error || !strings.Contains(last.Err.Error(), "longer than 1 seconds") {
		t.Errorf("last %+v", last)
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	other := newService(t, openaiText("leaked"))
	f := newFixture(t, settings.ProtocolOpenAI, nil, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	})
	_, _, last := f.ask("go")
	if last.Kind != agent.Error || other.count() != 0 {
		t.Errorf("last %+v, the other service got %d requests", last, other.count())
	}
}

func TestShorten(t *testing.T) {
	big := strings.Repeat("x", maxHistory)
	history := []msg{
		{role: roleUser, text: "keep me"},
		{role: roleTool, results: []result{{id: "1", text: big}}},
		{role: roleTool, results: []result{{id: "2", text: big}}},
	}
	shorten(history)
	if history[0].text != "keep me" || len(history[1].results[0].text) > keptResult+100 {
		t.Errorf("history %d %d", len(history[1].results[0].text), len(history[2].results[0].text))
	}
	if !strings.Contains(history[1].results[0].text, "dropped") {
		t.Error("no note")
	}
	// What is under the limit is left alone.
	small := []msg{{role: roleTool, results: []result{{text: strings.Repeat("y", 1000)}}}}
	shorten(small)
	if len(small[0].results[0].text) != 1000 {
		t.Error("a small history was cut")
	}
}

func TestNewErrors(t *testing.T) {
	p := settings.Profile{Backend: settings.BackendHTTP, Protocol: settings.ProtocolOpenAI, Model: "m"}
	p.CredentialsEnv = "APCODE_LLM_UNSET_KEY"
	if _, err := New(p, agent.Env{}); err == nil || !strings.Contains(err.Error(), "APCODE_LLM_UNSET_KEY") {
		t.Errorf("err = %v", err)
	}
	p.CredentialsEnv, p.Model = "", " "
	if _, err := New(p, agent.Env{}); err == nil {
		t.Error("a profile without a model started")
	}
	p.Model, p.Protocol = "m", "soap"
	if _, err := New(p, agent.Env{}); err == nil {
		t.Error("an unknown protocol started")
	}
	if anthropicURL("") != "https://api.anthropic.com/v1/messages" || anthropicURL("https://x.org/v1/") != "https://x.org/v1/messages" ||
		openaiURL("") != "https://api.openai.com/v1/chat/completions" || openaiURL("http://localhost:11434/v1/") != "http://localhost:11434/v1/chat/completions" {
		t.Error("addresses")
	}
}

func TestNotesAreInTheSystemPrompt(t *testing.T) {
	f := newFixture(t, settings.ProtocolOpenAI, nil, openaiText("ok"))
	f.ask("first")
	if strings.Contains(jsonOf(f.svc.requests[0]), "Notes of the project") {
		t.Error("notes from nowhere")
	}
	// The notes are read again at each step, so a change shows at once.
	if err := os.MkdirAll(filepath.Join(f.root, ".apcode"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(f.root, ".apcode", "context.md"), []byte("Always use tabs."), 0o644)
	f.ask("second")
	if body := jsonOf(f.svc.requests[1]); !strings.Contains(body, "Notes of the project") || !strings.Contains(body, "Always use tabs.") {
		t.Errorf("body %s", body)
	}
}

func TestErrorMessages(t *testing.T) {
	resp := func(status int) *http.Response { return &http.Response{StatusCode: status} }
	cases := map[string]string{
		`{"error":{"message":"nested"}}`: "nested",
		`{"error":"plain string"}`:       "plain string",
		`{"message":"top level"}`:        "top level",
		`not json at all`:                "not json at all",
		``:                               "Bad Gateway",
		strings.Repeat("x", 500):         strings.Repeat("x", 300) + "...",
	}
	for body, want := range cases {
		if got := errorMessage([]byte(body), resp(502)); got != want {
			t.Errorf("%q: got %q, want %q", body[:min(len(body), 20)], got, want)
		}
	}
	if got := cleanNetError(fmt.Errorf(`Post "http://x/y": dial tcp: connection refused`)); got != "connection refused" {
		t.Errorf("net error %q", got)
	}
	if got := cleanNetError(fmt.Errorf("plain")); got != "plain" {
		t.Errorf("plain %q", got)
	}
	for _, e := range []*apiError{{message: "down"}, {status: 429, message: "slow"}, {status: 400, message: "bad"}} {
		if apiMessage(e) == nil || e.Error() == "" {
			t.Errorf("no message for %+v", e)
		}
	}
	if !retriable(&apiError{}) || !retriable(&apiError{status: 529}) || retriable(&apiError{status: 400}) {
		t.Error("retriable")
	}
	if got := resetWait(http.Header{"Retry-After": {"Wed, 21 Oct 2037 07:28:00 GMT"}}, time.Now()); got < time.Hour {
		t.Errorf("date wait %v", got)
	}
	if got := resetWait(http.Header{}, time.Now()); got != 0 {
		t.Errorf("no headers: %v", got)
	}
}

func TestStreamFailures(t *testing.T) {
	waits := noSleep(t)
	_ = waits
	// The service reports an error in the middle of the stream, before any
	// text: it is retried; after text, it is told.
	overloaded := func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"type":"error","error":{"type":"overloaded_error","message":"busy now"}}`)
	}
	f := newFixture(t, settings.ProtocolAnthropic, nil, overloaded, anthropicText("fine"))
	if answer, _, last := f.ask("go"); last.Kind != agent.Done || answer != "fine" {
		t.Errorf("retry: %q %+v", answer, last)
	}
	afterText := func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"type":"content_block_start","index":0,"content_block":{"type":"text"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"partial"}}`,
			`{"type":"error","error":{"type":"api_error","message":"broke"}}`)
	}
	f = newFixture(t, settings.ProtocolAnthropic, nil, afterText)
	answer, _, last := f.ask("go")
	if last.Kind != agent.Error || answer != "partial" || f.svc.count() != 1 || !strings.Contains(last.Err.Error(), "broke") {
		t.Errorf("after text: %q %+v requests %d", answer, last, f.svc.count())
	}
	// A stream of the other protocol that carries an error.
	f = newFixture(t, settings.ProtocolOpenAI, nil, func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"error":{"message":"model not found"}}`)
	})
	if _, _, last = f.ask("go"); last.Kind != agent.Error || !strings.Contains(last.Err.Error(), "model not found") {
		t.Errorf("openai error: %+v", last)
	}
	// A cut answer is noted, and a call to an unknown tool is a result.
	f = newFixture(t, settings.ProtocolOpenAI, nil, func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"choices":[{"delta":{"content":"long"},"finish_reason":"length"}]}`, "[DONE]")
	})
	if _, notes, last := f.ask("go"); last.Kind != agent.Done || len(notes) != 1 || !strings.Contains(notes[0], "cut") {
		t.Errorf("cut: %v %+v", notes, last)
	}
	f = newFixture(t, settings.ProtocolOpenAI, nil, openaiTool("", "", "no_such_tool", `{broken`), openaiText("done"))
	if _, _, last = f.ask("go"); last.Kind != agent.Done {
		t.Fatalf("unknown tool: %+v", last)
	}
	again := jsonOf(f.svc.requests[1])
	if !strings.Contains(again, "unknown tool") || !strings.Contains(again, "call_1_0") {
		t.Errorf("second request %s", again)
	}
}

func TestCancelDuringTools(t *testing.T) {
	// The turn is cancelled while a tool runs: the model must still get a
	// result for each call at the next turn.
	root := t.TempDir()
	started := make(chan struct{})
	host := &blockingHost{started: started}
	set, err := tools.New(tools.Config{Root: root, Permissions: settings.Permissions{
		Read: settings.Allow, Write: settings.Allow, Run: settings.Ask, Outside: settings.Deny,
	}, Host: host})
	if err != nil {
		t.Fatal(err)
	}
	svc := newService(t,
		openaiTool("", "c1", "run_command", `{"command": "echo hi"}`),
		openaiText("recovered"))
	p := settings.Profile{Backend: settings.BackendHTTP, Protocol: settings.ProtocolOpenAI, Model: "m", Endpoint: svc.URL}
	b, err := New(p, agent.Env{Tools: set, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	f := &fixture{t: t, b: b, svc: svc}
	if err := b.Send(1, "run it"); err != nil {
		t.Fatal(err)
	}
	<-started
	b.Cancel()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if err := b.Send(2, "next"); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("still busy: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.turn = 2
	for ev := range b.Events() {
		if ev.Turn == 2 && ev.Kind == agent.Done {
			break
		}
	}
	body := jsonOf(svc.requests[len(svc.requests)-1])
	if !strings.Contains(body, "c1") || !strings.Contains(body, "cancelled") {
		t.Errorf("the call got no result: %s", body)
	}
}

// blockingHost holds an approval until the call is cancelled.
type blockingHost struct {
	started chan struct{}
}

func (h *blockingHost) Approve(ctx context.Context, r tools.Request) (tools.Decision, error) {
	close(h.started)
	<-ctx.Done()
	return tools.Denied, ctx.Err()
}
func (h *blockingHost) Review(context.Context, tools.Change) (bool, error) { return false, nil }
func (h *blockingHost) Show(tools.Activity)                                {}
func (h *blockingHost) Changed(string)                                     {}
func (h *blockingHost) Open(string) error                                  { return nil }
func (h *blockingHost) Ask(context.Context, tools.Poll) (tools.Answer, error) {
	return tools.Answer{}, nil
}
func (h *blockingHost) Handoff(context.Context, string, string) (string, error) { return "", nil }

func TestRegisterAndNoTools(t *testing.T) {
	restore := Register()
	if _, err := agent.New(settings.Profile{Backend: settings.BackendHTTP, Model: "m", Protocol: settings.ProtocolOpenAI}, agent.Env{}); err != nil {
		t.Errorf("registered backend: %v", err)
	}
	restore()
	if _, err := agent.New(settings.Profile{Backend: settings.BackendHTTP, Model: "m"}, agent.Env{}); err == nil {
		t.Error("the backend stayed registered")
	}
	// An agent with no tools answers a call of the model with an error.
	svc := newService(t, openaiTool("", "c", "read_file", `{}`), openaiText("ok"))
	b, err := New(settings.Profile{Backend: settings.BackendHTTP, Protocol: settings.ProtocolOpenAI, Model: "m", Endpoint: svc.URL}, agent.Env{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	f := &fixture{t: t, b: b, svc: svc}
	if _, _, last := f.ask("go"); last.Kind != agent.Done {
		t.Errorf("last %+v", last)
	}
	if !strings.Contains(jsonOf(svc.requests[1]), "no tools") {
		t.Errorf("request %s", jsonOf(svc.requests[1]))
	}
}
