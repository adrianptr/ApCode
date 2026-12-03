package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/aptecstudio/apcode/internal/i18n"
)

// anthropic speaks the Messages API.
type anthropic struct {
	url    string
	key    string
	client *http.Client
}

// anthropicURL gives the address of the messages from the one of the profile.
func anthropicURL(endpoint string) string {
	if endpoint == "" {
		endpoint = "https://api.anthropic.com"
	}
	endpoint = strings.TrimRight(endpoint, "/")
	if strings.HasSuffix(endpoint, "/v1") {
		return endpoint + "/messages"
	}
	return endpoint + "/v1/messages"
}

// body builds what is sent for a request.
func (a *anthropic) body(r request) map[string]any {
	var msgs []map[string]any
	for _, m := range r.msgs {
		switch m.role {
		case roleUser:
			msgs = append(msgs, map[string]any{"role": "user", "content": m.text})
		case roleAssistant:
			var blocks []map[string]any
			if m.text != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": m.text})
			}
			for _, c := range m.calls {
				blocks = append(blocks, map[string]any{"type": "tool_use", "id": c.id, "name": c.name, "input": c.args})
			}
			msgs = append(msgs, map[string]any{"role": "assistant", "content": blocks})
		case roleTool:
			var blocks []map[string]any
			for _, res := range m.results {
				blocks = append(blocks, map[string]any{
					"type": "tool_result", "tool_use_id": res.id, "content": res.text, "is_error": res.isError,
				})
			}
			msgs = append(msgs, map[string]any{"role": "user", "content": blocks})
		}
	}
	body := map[string]any{
		"model": r.model, "max_tokens": r.maxTokens, "messages": msgs, "stream": true,
	}
	if r.system != "" {
		body["system"] = r.system
	}
	if len(r.tools) > 0 {
		var specs []map[string]any
		for _, t := range r.tools {
			specs = append(specs, map[string]any{"name": t.Name, "description": t.Description, "input_schema": t.Schema})
		}
		body["tools"] = specs
	}
	return body
}

func (a *anthropic) stream(ctx context.Context, r request, onText func(string)) (reply, error) {
	header := map[string]string{"anthropic-version": "2023-06-01"}
	if a.key != "" {
		header["x-api-key"] = a.key
	}
	rc, err := post(ctx, a.client, a.url, header, a.body(r))
	if err != nil {
		return reply{}, err
	}
	defer rc.Close()

	var out reply
	var text strings.Builder
	type block struct {
		call  call
		input strings.Builder
		tool  bool
	}
	blocks := map[int]*block{}
	var order []int
	err = readSSE(rc, func(ev sseEvent) error {
		var e struct {
			Type         string `json:"type"`
			Index        int    `json:"index"`
			ContentBlock struct {
				Type string `json:"type"`
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"content_block"`
			Delta struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				PartialJSON string `json:"partial_json"`
				StopReason  string `json:"stop_reason"`
			} `json:"delta"`
			Error struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(ev.data), &e); err != nil {
			return nil
		}
		switch e.Type {
		case "content_block_start":
			b := &block{}
			if e.ContentBlock.Type == "tool_use" {
				b.tool = true
				b.call = call{id: e.ContentBlock.ID, name: e.ContentBlock.Name}
			}
			blocks[e.Index] = b
			order = append(order, e.Index)
		case "content_block_delta":
			switch e.Delta.Type {
			case "text_delta":
				text.WriteString(e.Delta.Text)
				onText(e.Delta.Text)
			case "input_json_delta":
				if b := blocks[e.Index]; b != nil {
					b.input.WriteString(e.Delta.PartialJSON)
				}
			}
		case "message_delta":
			if e.Delta.StopReason == "max_tokens" {
				out.cut = true
			}
		case "error":
			status := 500
			if e.Error.Type == "overloaded_error" {
				status = 529
			}
			return &apiError{status: status, message: e.Error.Message}
		}
		return nil
	})
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) {
			return out, err
		}
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		return out, &apiError{message: i18n.T("llm.bad_stream")}
	}
	out.text = text.String()
	for _, i := range order {
		if b := blocks[i]; b.tool {
			b.call.args = json.RawMessage(strings.TrimSpace(b.input.String()))
			if len(b.call.args) == 0 {
				b.call.args = json.RawMessage("{}")
			}
			out.calls = append(out.calls, b.call)
		}
	}
	return out, nil
}
