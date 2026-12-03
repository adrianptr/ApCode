package acp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// The tests start their own executable as an ACP agent: when the variable is
// set, TestMain runs the agent instead of the tests.
func fakeMain() bool {
	mode := os.Getenv("APCODE_FAKE_ACP")
	if mode == "" {
		return false
	}
	runFake(mode)
	return true
}

type fakeIO struct {
	in   *bufio.Reader
	next int
}

func (f *fakeIO) send(v any) {
	data, _ := json.Marshal(v)
	fmt.Fprintf(os.Stdout, "%s\n", data)
}

func (f *fakeIO) update(u map[string]any) {
	f.send(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionId": "s1", "update": u}})
}

func (f *fakeIO) text(s string) {
	f.update(map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": s}})
}

// request sends a request to the client and waits for its answer.
func (f *fakeIO) request(method string, params any) message {
	f.next++
	id := 1000 + f.next
	f.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	for {
		m, ok := f.read()
		if !ok {
			os.Exit(0)
		}
		if m.Method == "" && m.ID != nil {
			var got int
			json.Unmarshal(*m.ID, &got)
			if got == id {
				return m
			}
		}
	}
}

func (f *fakeIO) read() (message, bool) {
	line, err := f.in.ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return message{}, false
	}
	var m message
	json.Unmarshal(line, &m)
	return m, true
}

func (f *fakeIO) respond(m message, result any) {
	f.send(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": result})
}

func runFake(mode string) {
	f := &fakeIO{in: bufio.NewReaderSize(os.Stdin, 1<<20)}
	authed := false
	for {
		m, ok := f.read()
		if !ok {
			return
		}
		switch m.Method {
		case "initialize":
			if mode == "alwayscrash" {
				os.Exit(3)
			}
			version := 1
			if mode == "badversion" {
				version = 7
			}
			methods := []any{}
			if mode == "auth" {
				methods = append(methods, map[string]any{"id": "login", "name": "Browser login"})
			}
			f.respond(m, map[string]any{"protocolVersion": version, "authMethods": methods})
		case "authenticate":
			fmt.Fprintln(os.Stderr, "Open https://example.org/login?code=42 to log in")
			authed = true
			f.respond(m, map[string]any{})
		case "session/new":
			if mode == "auth" && !authed {
				f.send(map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": map[string]any{"code": -32000, "message": "auth required"}})
				continue
			}
			f.respond(m, map[string]any{"sessionId": "s1"})
		case "session/prompt":
			var p struct {
				Prompt []struct{ Text string } `json:"prompt"`
			}
			json.Unmarshal(m.Params, &p)
			last := p.Prompt[len(p.Prompt)-1].Text
			if strings.TrimSpace(last) == "blocks" {
				f.text(fmt.Sprintf("blocks=%d first=%q", len(p.Prompt), p.Prompt[0].Text))
				f.respond(m, map[string]any{"stopReason": "end_turn"})
				continue
			}
			prompt(f, m, strings.TrimSpace(last))
		}
	}
}

func prompt(f *fakeIO, m message, text string) {
	done := func(reason string) { f.respond(m, map[string]any{"stopReason": reason}) }
	cmd, arg, _ := strings.Cut(text, " ")
	switch cmd {
	case "hello":
		f.text("Hi ")
		f.text("there")
		done("end_turn")
	case "crash":
		f.text("starting")
		os.Exit(1)
	case "env":
		f.text("key=" + os.Getenv("APCODE_ACP_KEY") + " other=" + os.Getenv("APCODE_OTHER_KEY") + " cwd=" + mustGetwd())
		done("end_turn")
	case "hang":
		f.text("working")
		for {
			n, ok := f.read()
			if !ok {
				os.Exit(0)
			}
			if n.Method == "session/cancel" {
				done("cancelled")
				return
			}
		}
	case "edit":
		// arg is the absolute path of a file.
		read := f.request("fs/read_text_file", map[string]any{"sessionId": "s1", "path": arg})
		var content struct{ Content string }
		json.Unmarshal(read.Result, &content)
		f.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "t1", "title": "Edit file", "kind": "edit", "status": "pending"})
		perm := f.request("session/request_permission", map[string]any{
			"sessionId": "s1",
			"toolCall":  map[string]any{"toolCallId": "t1", "title": "Edit file", "kind": "edit"},
			"options": []any{
				map[string]any{"optionId": "yes-once", "name": "Allow", "kind": "allow_once"},
				map[string]any{"optionId": "yes-always", "name": "Always", "kind": "allow_always"},
				map[string]any{"optionId": "no", "name": "Reject", "kind": "reject_once"},
			},
		})
		var raw struct {
			Outcome map[string]string `json:"outcome"`
		}
		json.Unmarshal(perm.Result, &raw)
		chosen := raw.Outcome["optionId"]
		if raw.Outcome["outcome"] == "cancelled" {
			chosen = "cancelled"
		}
		wrote := "no"
		if strings.HasPrefix(chosen, "yes") {
			w := f.request("fs/write_text_file", map[string]any{"sessionId": "s1", "path": arg, "content": "new\n"})
			wrote = "yes"
			if w.Error != nil {
				wrote = "error:" + w.Error.Message
			}
			f.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "t1", "status": "completed",
				"content": []any{map[string]any{"type": "diff", "path": arg, "oldText": content.Content, "newText": "new\n"}}})
		} else {
			f.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "t1", "status": "failed"})
		}
		missing := f.request("fs/read_text_file", map[string]any{"sessionId": "s1", "path": arg + ".missing"})
		code := 0
		if missing.Error != nil {
			code = missing.Error.Code
		}
		f.text(fmt.Sprintf("read=%q perm=%s wrote=%s missing=%d", content.Content, chosen, wrote, code))
		done("end_turn")
	case "run":
		create := f.request("terminal/create", map[string]any{"sessionId": "s1", "command": "sh", "args": []string{"-c", "echo term-out; exit 4"}})
		var id struct {
			TerminalID string `json:"terminalId"`
		}
		json.Unmarshal(create.Result, &id)
		if create.Error != nil {
			f.text("create failed: " + create.Error.Message)
			done("end_turn")
			return
		}
		f.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "t2", "title": "echo term-out", "kind": "execute", "status": "in_progress",
			"content": []any{map[string]any{"type": "terminal", "terminalId": id.TerminalID}}})
		wait := f.request("terminal/wait_for_exit", map[string]any{"sessionId": "s1", "terminalId": id.TerminalID})
		var exit struct{ ExitCode int }
		json.Unmarshal(wait.Result, &exit)
		out := f.request("terminal/output", map[string]any{"sessionId": "s1", "terminalId": id.TerminalID})
		var o struct {
			Output     string
			ExitStatus *struct{ ExitCode int } `json:"exitStatus"`
		}
		json.Unmarshal(out.Result, &o)
		f.request("terminal/release", map[string]any{"sessionId": "s1", "terminalId": id.TerminalID})
		f.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "t2", "status": "completed"})
		f.text(fmt.Sprintf("exit=%d output=%q status=%t", exit.ExitCode, strings.TrimSpace(o.Output), o.ExitStatus != nil))
		done("end_turn")
	default:
		f.text("unknown: " + text)
		done("end_turn")
	}
}

func mustGetwd() string {
	d, _ := os.Getwd()
	return d
}
