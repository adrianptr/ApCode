// Package mcp is the server of the Model Context Protocol that ApCode gives to
// the command line agents, so that they can talk to each other. It speaks
// JSON-RPC over the standard input and output, one message for each line, and
// passes the calls of the tools to the running ApCode.
package mcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/adrianptr/apcode/internal/bridge"
)

// Name is the name of the server, as the agents see it.
const Name = "apcode"

// The names of the tools.
const (
	ListAgents  = "list_agents"
	SendMessage = "send_message"
	ReadNotes   = "read_notes"
	WriteNotes  = "write_notes"
)

// Harmless are the tools that an agent may use without asking the user: they
// change no file. A message still waits until its recipient can take it.
var Harmless = []string{ListAgents, SendMessage, ReadNotes}

// protocolVersion is the version offered to a client that names none.
const protocolVersion = "2025-06-18"

// maxLine is the largest message of the client.
const maxLine = 4 << 20

const instructions = "You run inside ApCode, an editor where several AI agents work on the same project. " +
	"Use list_agents to see who else is there, and send_message to ask them something or to tell them what you did. " +
	"A message from another agent arrives as your next prompt; answer it with send_message. " +
	"Do not send messages that only acknowledge another one."

type tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

var noArguments = json.RawMessage(`{"type":"object","properties":{}}`)

var tools = []tool{
	{ListAgents, "List the other AI agents that are open in this project of ApCode.", noArguments},
	{SendMessage, "Send a message to another agent of this project. It is typed in its prompt when it is free, so do not wait for an answer: it arrives later as a prompt of yours.",
		json.RawMessage(`{"type":"object","properties":{"to":{"type":"string","description":"The name of the agent, as list_agents gives it."},"message":{"type":"string","description":"What to tell it, with the context it needs."}},"required":["to","message"]}`)},
	{ReadNotes, "Read the notes of the project, which the user and the agents share: decisions, conventions, who is doing what.", noArguments},
	{WriteNotes, "Replace the notes of the project with a new text. Read them first, and keep what others wrote.",
		json.RawMessage(`{"type":"object","properties":{"content":{"type":"string"}},"required":["content"]}`)},
}

type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type reply struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Serve answers the client until its input ends. Each call of a tool becomes a
// request for call, which gets no agent: the caller adds it.
func Serve(in io.Reader, out io.Writer, version string, call func(bridge.Request) (string, error)) error {
	lines := bufio.NewScanner(in)
	lines.Buffer(make([]byte, 64<<10), maxLine)
	encoder := json.NewEncoder(out)
	for lines.Scan() {
		var m message
		if err := json.Unmarshal(lines.Bytes(), &m); err != nil {
			continue
		}
		// A notification, or a response, expects no answer.
		if len(m.ID) == 0 || m.Method == "" {
			continue
		}
		r := reply{JSONRPC: "2.0", ID: m.ID}
		switch m.Method {
		case "initialize":
			var params struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			json.Unmarshal(m.Params, &params)
			if params.ProtocolVersion == "" {
				params.ProtocolVersion = protocolVersion
			}
			r.Result = map[string]any{
				"protocolVersion": params.ProtocolVersion,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": Name, "version": version},
				"instructions":    instructions,
			}
		case "ping":
			r.Result = map[string]any{}
		case "tools/list":
			r.Result = map[string]any{"tools": tools}
		case "tools/call":
			text, err := run(m.Params, call)
			if err != nil {
				text = err.Error()
			}
			r.Result = map[string]any{
				"content": []any{map[string]any{"type": "text", "text": text}},
				"isError": err != nil,
			}
		default:
			r.Error = &rpcError{-32601, "method not found"}
		}
		if err := encoder.Encode(r); err != nil {
			return err
		}
	}
	return lines.Err()
}

// run turns the call of a tool into a request.
func run(params json.RawMessage, call func(bridge.Request) (string, error)) (string, error) {
	var p struct {
		Name      string `json:"name"`
		Arguments struct {
			To      string `json:"to"`
			Message string `json:"message"`
			Content string `json:"content"`
		} `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return "", errors.New("the arguments are not valid")
	}
	a := p.Arguments
	switch p.Name {
	case ListAgents:
		return call(bridge.Request{Op: bridge.OpAgents})
	case SendMessage:
		if strings.TrimSpace(a.To) == "" || strings.TrimSpace(a.Message) == "" {
			return "", errors.New("to and message are needed")
		}
		return call(bridge.Request{Op: bridge.OpSend, To: a.To, Text: a.Message})
	case ReadNotes:
		return call(bridge.Request{Op: bridge.OpReadNotes})
	case WriteNotes:
		return call(bridge.Request{Op: bridge.OpWriteNotes, Text: a.Content})
	}
	return "", errors.New("there is no tool with this name")
}
