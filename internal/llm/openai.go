package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/aptecstudio/apcode/internal/i18n"
)

// openai speaks Chat Completions, as many services do.
type openai struct {
	url    string
	key    string
	client *http.Client
}

// openaiURL gives the address of the completions from the one of the profile.
func openaiURL(endpoint string) string {
	if endpoint == "" {
		endpoint = "https://api.openai.com/v1"
	}
	return strings.TrimRight(endpoint, "/") + "/chat/completions"
}

func (o *openai) body(r request) map[string]any {
	var msgs []map[string]any
	if r.system != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": r.system})
	}
	for _, m := range r.msgs {
		switch m.role {
		case roleUser:
			msgs = append(msgs, map[string]any{"role": "user", "content": m.text})
		case roleAssistant:
			msg := map[string]any{"role": "assistant"}
			if m.text != "" {
				msg["content"] = m.text
			}
			var calls []map[string]any
			for _, c := range m.calls {
				calls = append(calls, map[string]any{
					"id": c.id, "type": "function",
					"function": map[string]any{"name": c.name, "arguments": string(c.args)},
				})
			}
			if len(calls) > 0 {
				msg["tool_calls"] = calls
			}
			msgs = append(msgs, msg)
		case roleTool:
			for _, res := range m.results {
				msgs = append(msgs, map[string]any{"role": "tool", "tool_call_id": res.id, "content": res.text})
			}
		}
	}
	body := map[string]any{"model": r.model, "messages": msgs, "stream": true}
	if r.maxTokens > 0 {
		body["max_tokens"] = r.maxTokens
	}
	if len(r.tools) > 0 {
		var specs []map[string]any
		for _, t := range r.tools {
			specs = append(specs, map[string]any{
				"type":     "function",
				"function": map[string]any{"name": t.Name, "description": t.Description, "parameters": t.Schema},
			})
		}
		body["tools"] = specs
	}
	return body
}

func (o *openai) stream(ctx context.Context, r request, onText func(string)) (reply, error) {
	header := map[string]string{}
	if o.key != "" {
		header["Authorization"] = "Bearer " + o.key
	}
	rc, err := post(ctx, o.client, o.url, header, o.body(r))
	if err != nil {
		return reply{}, err
	}
	defer rc.Close()

	var out reply
	var text strings.Builder
	calls := map[int]*call{}
	args := map[int]*strings.Builder{}
	err = readSSE(rc, func(ev sseEvent) error {
		if strings.TrimSpace(ev.data) == "[DONE]" {
			return nil
		}
		var e struct {
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(ev.data), &e); err != nil {
			return nil
		}
		if e.Error != nil {
			return &apiError{status: 500, message: e.Error.Message}
		}
		for _, ch := range e.Choices {
			if ch.Delta.Content != "" {
				text.WriteString(ch.Delta.Content)
				onText(ch.Delta.Content)
			}
			for _, tc := range ch.Delta.ToolCalls {
				c := calls[tc.Index]
				if c == nil {
					c = &call{}
					calls[tc.Index] = c
					args[tc.Index] = &strings.Builder{}
				}
				if tc.ID != "" {
					c.id = tc.ID
				}
				if tc.Function.Name != "" {
					c.name = tc.Function.Name
				}
				args[tc.Index].WriteString(tc.Function.Arguments)
			}
			if ch.FinishReason == "length" {
				out.cut = true
			}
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
	var indexes []int
	for i := range calls {
		indexes = append(indexes, i)
	}
	sort.Ints(indexes)
	for _, i := range indexes {
		c := calls[i]
		c.args = json.RawMessage(strings.TrimSpace(args[i].String()))
		if len(c.args) == 0 {
			c.args = json.RawMessage("{}")
		}
		out.calls = append(out.calls, *c)
	}
	return out, nil
}
