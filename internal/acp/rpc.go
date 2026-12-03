package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
)

// The error codes of the protocol.
const (
	codeInvalidParams  = -32602
	codeMethodNotFound = -32601
	codeInternal       = -32603
	codeAuthRequired   = -32000
	codeNotFound       = -32002
)

// rpcError is an error of JSON-RPC, as the agent sends it or as ApCode answers.
type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *rpcError) Error() string {
	return fmt.Sprintf("%s (%d)", e.Message, e.Code)
}

// message is one line of the protocol.
type message struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method,omitempty"`
	Params  json.RawMessage  `json:"params,omitempty"`
	Result  json.RawMessage  `json:"result,omitempty"`
	Error   *rpcError        `json:"error,omitempty"`
}

// errClosed reports that the agent is gone.
var errClosed = errors.New("the connection to the agent ended")

// conn is a JSON-RPC connection over the input and output of a program, with one
// message on each line. Both sides can send requests.
type conn struct {
	w   io.Writer
	wmu sync.Mutex

	mu      sync.Mutex
	next    int64
	pending map[int64]chan message

	// onRequest answers a request of the agent. It runs in its own goroutine.
	onRequest func(method string, params json.RawMessage) (any, error)
	// onNotify handles a notification, in the order they arrive.
	onNotify func(method string, params json.RawMessage)

	closed chan struct{}
}

// newConn starts reading from r. The handlers may be nil.
func newConn(r io.Reader, w io.Writer, onRequest func(string, json.RawMessage) (any, error), onNotify func(string, json.RawMessage)) *conn {
	c := &conn{w: w, pending: make(map[int64]chan message), onRequest: onRequest, onNotify: onNotify, closed: make(chan struct{})}
	go c.read(r)
	return c
}

// read takes the messages until the input ends.
func (c *conn) read(r io.Reader) {
	defer func() {
		c.mu.Lock()
		close(c.closed)
		c.pending = nil
		c.mu.Unlock()
	}()
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			c.dispatch(line)
		}
		if err != nil {
			return
		}
	}
}

func (c *conn) dispatch(line []byte) {
	var m message
	if json.Unmarshal(line, &m) != nil {
		// Something that is not a message, such as a stray line of text.
		return
	}
	switch {
	case m.Method != "" && m.ID != nil:
		go c.answer(m)
	case m.Method != "":
		if c.onNotify != nil {
			c.onNotify(m.Method, m.Params)
		}
	case m.ID != nil:
		var id int64
		if json.Unmarshal(*m.ID, &id) != nil {
			return
		}
		c.mu.Lock()
		ch := c.pending[id]
		delete(c.pending, id)
		c.mu.Unlock()
		if ch != nil {
			ch <- m
		}
	}
}

// answer runs the handler of a request and sends what it returns.
func (c *conn) answer(m message) {
	var result any
	var err error
	if c.onRequest == nil {
		err = &rpcError{Code: codeMethodNotFound, Message: "method not found"}
	} else {
		result, err = c.onRequest(m.Method, m.Params)
	}
	reply := map[string]any{"jsonrpc": "2.0", "id": m.ID}
	if err != nil {
		var re *rpcError
		if !errors.As(err, &re) {
			re = &rpcError{Code: codeInternal, Message: err.Error()}
		}
		reply["error"] = re
	} else {
		if result == nil {
			result = struct{}{}
		}
		reply["result"] = result
	}
	c.send(reply)
}

// send writes a message on a line.
func (c *conn) send(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, err = c.w.Write(append(data, '\n'))
	return err
}

// call sends a request, and waits for the answer, which is read into result.
func (c *conn) call(ctx context.Context, method string, params, result any) error {
	c.mu.Lock()
	if c.pending == nil {
		c.mu.Unlock()
		return errClosed
	}
	c.next++
	id := c.next
	ch := make(chan message, 1)
	c.pending[id] = ch
	c.mu.Unlock()

	if err := c.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		c.forget(id)
		return err
	}
	select {
	case m := <-ch:
		if m.Error != nil {
			return m.Error
		}
		if result != nil && len(m.Result) > 0 {
			return json.Unmarshal(m.Result, result)
		}
		return nil
	case <-ctx.Done():
		c.forget(id)
		return ctx.Err()
	case <-c.closed:
		return errClosed
	}
}

func (c *conn) forget(id int64) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

// notify sends a notification.
func (c *conn) notify(method string, params any) {
	c.send(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}
