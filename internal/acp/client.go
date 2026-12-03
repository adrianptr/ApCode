package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/aptecstudio/apcode/internal/agent"
	"github.com/aptecstudio/apcode/internal/tools"
)

// toolContent is one piece of the content of a tool call.
type toolContent struct {
	Type    string `json:"type"`
	Content struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Path       string  `json:"path"`
	OldText    *string `json:"oldText"`
	NewText    string  `json:"newText"`
	TerminalID string  `json:"terminalId"`
}

// handleNotify takes the notifications of the agent: the updates of the session.
func (s *session) handleNotify(method string, params json.RawMessage) {
	if method != "session/update" {
		return
	}
	var p struct {
		Update json.RawMessage `json:"update"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	var kind struct {
		SessionUpdate string `json:"sessionUpdate"`
	}
	if json.Unmarshal(p.Update, &kind) != nil {
		return
	}
	switch kind.SessionUpdate {
	case "agent_message_chunk":
		var u struct {
			Content struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if json.Unmarshal(p.Update, &u) == nil && u.Content.Type == "text" && u.Content.Text != "" {
			s.b.emit(agent.Event{Turn: int(s.b.turn.Load()), Kind: agent.Text, Text: u.Content.Text})
		}
	case "tool_call", "tool_call_update":
		s.toolUpdate(p.Update)
	}
}

// toolUpdate keeps what an update says about a tool call, and shows the call.
func (s *session) toolUpdate(raw json.RawMessage) {
	var u struct {
		ID      string         `json:"toolCallId"`
		Title   *string        `json:"title"`
		Kind    *string        `json:"kind"`
		Status  *string        `json:"status"`
		Content *[]toolContent `json:"content"`
	}
	if json.Unmarshal(raw, &u) != nil || u.ID == "" {
		return
	}
	s.umu.Lock()
	c := s.state[u.ID]
	if c == nil {
		c = &callState{status: "pending"}
		s.state[u.ID] = c
	}
	if u.Title != nil {
		c.title = *u.Title
	}
	if u.Kind != nil {
		c.kind = *u.Kind
	}
	if u.Status != nil {
		c.status = *u.Status
	}
	if u.Content != nil {
		c.content = *u.Content
	}
	title, text, state := s.render(c)
	s.umu.Unlock()
	s.b.emit(agent.Event{
		Turn: int(s.b.turn.Load()), Kind: agent.Activity,
		Call: s.b.callNumber(u.ID), Title: title, Text: text, State: state,
	})
}

// render turns a tool call into what the conversation shows. The title starts
// with the word that the interface knows, so that changes get their colors.
func (s *session) render(c *callState) (title, text string, state int) {
	title = c.title
	switch c.kind {
	case "execute":
		title = "$ " + c.title
	case "edit", "delete", "read", "search", "fetch", "move":
		title = c.kind + " " + c.title
	}
	var parts []string
	for _, item := range c.content {
		switch item.Type {
		case "content":
			if item.Content.Type == "text" && item.Content.Text != "" {
				parts = append(parts, item.Content.Text)
			}
		case "diff":
			old := ""
			if item.OldText != nil {
				old = *item.OldText
			}
			parts = append(parts, tools.Unified(tools.Diff(old, item.NewText), 3))
		case "terminal":
			s.tmu.Lock()
			t := s.terminals[item.TerminalID]
			s.tmu.Unlock()
			if t != nil {
				out, _, _, _ := t.Output()
				parts = append(parts, out)
			}
		}
	}
	text = strings.TrimRight(strings.Join(parts, "\n"), "\n")
	switch c.status {
	case "completed":
		state = agent.ToolDone
	case "failed":
		state = agent.ToolFailed
	}
	return title, text, state
}

// handleRequest answers the requests of the agent: permissions, files and
// terminals.
func (s *session) handleRequest(method string, params json.RawMessage) (any, error) {
	ctx := s.b.ctx
	switch method {
	case "session/request_permission":
		return s.permission(ctx, params)
	case "fs/read_text_file":
		var p struct {
			Path  string `json:"path"`
			Line  int    `json:"line"`
			Limit int    `json:"limit"`
		}
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		if err := absolute(p.Path); err != nil {
			return nil, err
		}
		text, err := s.b.set.ReadText(ctx, p.Path, p.Line, p.Limit)
		if err != nil {
			return nil, s.failure(err)
		}
		return map[string]string{"content": text}, nil
	case "fs/write_text_file":
		var p struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		if err := absolute(p.Path); err != nil {
			return nil, err
		}
		if err := s.b.set.WriteText(ctx, p.Path, p.Content); err != nil {
			return nil, s.failure(err)
		}
		return nil, nil
	case "terminal/create", "terminal/output", "terminal/wait_for_exit", "terminal/kill", "terminal/release":
		return s.terminal(ctx, method, params)
	}
	return nil, &rpcError{Code: codeMethodNotFound, Message: "method not found: " + method}
}

func decode(params json.RawMessage, v any) error {
	if err := json.Unmarshal(params, v); err != nil {
		return &rpcError{Code: codeInvalidParams, Message: "the parameters are not valid"}
	}
	return nil
}

// absolute checks that a path from the agent is absolute, as the protocol says.
func absolute(path string) error {
	if path == "" || !(strings.HasPrefix(path, "/") || strings.Contains(path, `:\`) || strings.Contains(path, ":/") || strings.HasPrefix(path, `\\`)) {
		return &rpcError{Code: codeInvalidParams, Message: "the path must be absolute"}
	}
	return nil
}

// failure turns an error of a tool into an error of the protocol.
func (s *session) failure(err error) error {
	if errors.Is(err, tools.ErrNotFound) {
		data, _ := json.Marshal(map[string]string{"sessionId": s.id})
		return &rpcError{Code: codeNotFound, Message: "not found", Data: data}
	}
	return err
}

// permission asks the user to allow what the agent wants to do, and maps the
// answer to one of the options that the agent offered.
func (s *session) permission(ctx context.Context, params json.RawMessage) (any, error) {
	var p struct {
		ToolCall struct {
			Title string `json:"title"`
			Kind  string `json:"kind"`
		} `json:"toolCall"`
		Options []struct {
			ID   string `json:"optionId"`
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"options"`
	}
	if err := decode(params, &p); err != nil {
		return nil, err
	}
	cancelled := map[string]any{"outcome": map[string]string{"outcome": "cancelled"}}
	pick := func(kinds ...string) string {
		for _, kind := range kinds {
			for _, o := range p.Options {
				if o.Kind == kind {
					return o.ID
				}
			}
		}
		return ""
	}

	// A cancelled turn answers what is waiting with the outcome that says so.
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		s.b.mu.Lock()
		ch := s.b.cancelCh
		s.b.mu.Unlock()
		select {
		case <-ch:
			cancel()
		case <-pctx.Done():
		}
	}()

	detail := p.ToolCall.Title
	if detail == "" {
		detail = p.ToolCall.Kind
	}
	if p.ToolCall.Kind != "" && p.ToolCall.Title != "" {
		detail = p.ToolCall.Kind + ": " + p.ToolCall.Title
	}
	d, err := s.b.set.Permission(pctx, detail, "acp:"+p.ToolCall.Kind+":"+p.ToolCall.Title)
	if err != nil {
		return cancelled, nil
	}
	var id string
	switch d {
	case tools.Session:
		id = pick("allow_always", "allow_once")
	case tools.Once:
		id = pick("allow_once", "allow_always")
	default:
		id = pick("reject_once", "reject_always")
	}
	if id == "" {
		return cancelled, nil
	}
	return map[string]any{"outcome": map[string]string{"outcome": "selected", "optionId": id}}, nil
}

// terminal serves the methods of the terminals of the agent.
func (s *session) terminal(ctx context.Context, method string, params json.RawMessage) (any, error) {
	if method == "terminal/create" {
		var p struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
			Cwd     string   `json:"cwd"`
			Limit   int      `json:"outputByteLimit"`
		}
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		if p.Command == "" {
			return nil, &rpcError{Code: codeInvalidParams, Message: "the command is empty"}
		}
		t, err := s.b.set.StartTerminal(ctx, p.Command, p.Args, p.Cwd, p.Limit)
		if err != nil {
			return nil, err
		}
		s.tmu.Lock()
		s.nextTerm++
		id := fmt.Sprintf("term-%d", s.nextTerm)
		s.terminals[id] = t
		s.tmu.Unlock()
		return map[string]string{"terminalId": id}, nil
	}

	var p struct {
		TerminalID string `json:"terminalId"`
	}
	if err := decode(params, &p); err != nil {
		return nil, err
	}
	s.tmu.Lock()
	t := s.terminals[p.TerminalID]
	s.tmu.Unlock()
	if t == nil {
		data, _ := json.Marshal(map[string]string{"sessionId": s.id})
		return nil, &rpcError{Code: codeNotFound, Message: "no such terminal", Data: data}
	}
	switch method {
	case "terminal/output":
		out, truncated, exited, code := t.Output()
		result := map[string]any{"output": out, "truncated": truncated, "exitStatus": nil}
		if exited {
			result["exitStatus"] = map[string]any{"exitCode": code, "signal": nil}
		}
		return result, nil
	case "terminal/wait_for_exit":
		code, err := t.Wait(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"exitCode": code, "signal": nil}, nil
	case "terminal/kill":
		t.Kill()
	case "terminal/release":
		t.Release()
		s.tmu.Lock()
		delete(s.terminals, p.TerminalID)
		s.tmu.Unlock()
	}
	return nil, nil
}
