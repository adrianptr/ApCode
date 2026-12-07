// Package bridge connects the programs that an agent starts, such as the MCP
// server and the hooks of ApCode, to the running ApCode. It is a local socket
// in a folder that only the user can open, with one request and one response
// for each connection, both written as JSON.
package bridge

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

// The operations of a request.
const (
	OpAgents     = "agents"      // List the agents of the project.
	OpSend       = "send"        // Send a message to an agent.
	OpReadNotes  = "read_notes"  // Read the notes of the project.
	OpWriteNotes = "write_notes" // Replace the notes of the project.
	OpDone       = "done"        // The agent finished its turn.
	OpBusy       = "busy"        // The agent is working, or asks a question.
)

// Request is what a program of an agent asks.
type Request struct {
	Agent string `json:"agent"` // The token of the agent that asks.
	Op    string `json:"op"`
	To    string `json:"to,omitempty"`
	Text  string `json:"text,omitempty"`
}

// Response is the answer of ApCode.
type Response struct {
	Text  string `json:"text,omitempty"`
	Error string `json:"error,omitempty"`
}

// maxMessage is the largest request or response.
const maxMessage = 256 << 10

// timeout is how long one exchange may take.
const timeout = 10 * time.Second

// Server listens for the requests.
type Server struct {
	// Dir is a private folder, which is removed when the server is closed. The
	// files that an agent needs to start can be kept there.
	Dir string
	// Socket is the path of the socket.
	Socket string

	listener net.Listener
}

// Listen creates the folder and the socket, and answers each request with the
// handler, which is called from its own goroutine.
func Listen(handle func(Request) Response) (*Server, error) {
	dir, err := os.MkdirTemp("", "apcode-")
	if err != nil {
		return nil, err
	}
	socket := filepath.Join(dir, "bridge")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	s := &Server{Dir: dir, Socket: socket, listener: listener}
	go s.accept(handle)
	return s, nil
}

func (s *Server) accept(handle func(Request) Response) {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(timeout))
			var request Request
			if err := json.NewDecoder(io.LimitReader(conn, maxMessage)).Decode(&request); err != nil {
				return
			}
			json.NewEncoder(conn).Encode(handle(request))
		}()
	}
}

// Close stops listening and removes the folder.
func (s *Server) Close() error {
	return errors.Join(s.listener.Close(), os.RemoveAll(s.Dir))
}

// Call sends a request to the server at a socket, and returns the text of the
// response, or its error.
func Call(socket string, request Request) (string, error) {
	conn, err := net.DialTimeout("unix", socket, timeout)
	if err != nil {
		return "", errors.New("ApCode is not running any more")
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(timeout))
	if err := json.NewEncoder(conn).Encode(request); err != nil {
		return "", err
	}
	var response Response
	if err := json.NewDecoder(io.LimitReader(conn, maxMessage)).Decode(&response); err != nil {
		return "", errors.New("ApCode did not answer")
	}
	if response.Error != "" {
		return "", errors.New(response.Error)
	}
	return response.Text, nil
}
