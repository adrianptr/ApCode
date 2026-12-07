package mcp

import (
	"errors"
	"strings"
	"testing"

	"github.com/adrianptr/apcode/internal/bridge"
)

func TestServe(t *testing.T) {
	var got []bridge.Request
	call := func(r bridge.Request) (string, error) {
		got = append(got, r)
		if r.Op == bridge.OpAgents {
			return "", errors.New("nobody")
		}
		return "sent", nil
	}
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`not json`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"send_message","arguments":{"to":"Codex","message":"hi"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"list_agents"}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"send_message","arguments":{"to":"Codex"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"resources/list"}`,
	}, "\n")
	var out strings.Builder
	if err := Serve(strings.NewReader(in), &out, "1.0", call); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	want := []string{
		`"protocolVersion":"2025-03-26"`, `"name":"send_message"`, `"text":"sent"`,
		`"isError":true`, `to and message are needed`, `-32601`,
	}
	if len(lines) != len(want) {
		t.Fatalf("%d answers:\n%s", len(lines), out.String())
	}
	for i, w := range want {
		if !strings.Contains(lines[i], w) {
			t.Errorf("answer %d has no %s: %s", i, w, lines[i])
		}
	}
	if len(got) != 2 || got[0] != (bridge.Request{Op: bridge.OpSend, To: "Codex", Text: "hi"}) {
		t.Errorf("requests %+v", got)
	}
}
