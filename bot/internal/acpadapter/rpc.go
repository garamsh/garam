package acpadapter

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
)

// message is one JSON-RPC 2.0 message of ACP's stdio transport, one per line: a request when it has
// a method and an id, a notification when it has a method alone, and a response otherwise.
type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// rpcError is a JSON-RPC error, which an ACP agent answers a request it refuses with.
type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *rpcError) Error() string {
	if e.Message == "" {
		return "error " + strconv.Itoa(e.Code)
	}

	return e.Message
}

// The JSON-RPC error codes the bridge sends or reads.
const (
	codeMethodNotFound = -32601
	// codeAuthRequired is ACP's answer to a request the agent takes only once a login is set up.
	codeAuthRequired = -32000
)

// errExited is what a call waiting on an agent that has exited returns.
var errExited = errors.New("the agent exited")

// handler answers what the agent sends the client: a request, whose result it returns or whose
// error it refuses with, and a notification, whose answer is dropped.
type handler func(method string, params json.RawMessage) (any, *rpcError)

// conn is the client's side of one ACP connection: requests it sends and the answers it waits for,
// and what the agent sends, handed to its handler in the order it arrives.
type conn struct {
	handle handler

	wmu sync.Mutex
	w   io.Writer

	mu      sync.Mutex
	next    int
	pending map[string]chan message
	// done is closed once the agent's output has ended, after which no call is answered.
	done chan struct{}
}

// newConn reads r until it ends, handing what the agent sends to handle.
func newConn(r io.Reader, w io.Writer, handle handler) *conn {
	c := &conn{handle: handle, w: w, pending: map[string]chan message{}, done: make(chan struct{})}
	go c.read(r)

	return c
}

func (c *conn) read(r io.Reader) {
	defer close(c.done)
	scanner := bufio.NewScanner(r)
	// An agent's line can carry a whole file's content, or a long list of models.
	scanner.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)
	for scanner.Scan() {
		var m message
		if err := json.Unmarshal(scanner.Bytes(), &m); err != nil {
			// A line that is not JSON-RPC is the agent's own output, not the protocol's.
			continue
		}
		switch {
		case m.Method != "" && len(m.ID) > 0:
			result, refusal := c.handle(m.Method, m.Params)
			c.answer(m.ID, result, refusal)
		case m.Method != "":
			c.handle(m.Method, m.Params)
		case len(m.ID) > 0:
			c.mu.Lock()
			reply, ok := c.pending[string(m.ID)]
			delete(c.pending, string(m.ID))
			c.mu.Unlock()
			if ok {
				reply <- m
			}
		}
	}
	// The rest is read and dropped, so the agent does not block on a pipe nobody reads.
	_, _ = io.Copy(io.Discard, r)
}

// call sends a request and waits for its answer, decoding its result into result where it is not
// nil. It returns the agent's refusal as an *rpcError, errExited where the agent's output ended
// first, and ctx's error where ctx ended first.
func (c *conn) call(ctx context.Context, method string, params, result any) error {
	c.mu.Lock()
	c.next++
	id := strconv.Itoa(c.next)
	reply := make(chan message, 1)
	c.pending[id] = reply
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}()
	if err := c.send(message{ID: json.RawMessage(id), Method: method}, params); err != nil {
		return err
	}
	select {
	case m := <-reply:
		if m.Error != nil {
			return m.Error
		}
		if result == nil {
			return nil
		}
		if err := json.Unmarshal(m.Result, result); err != nil {
			return fmt.Errorf("the agent's answer to %s: %w", method, err)
		}
		return nil
	case <-c.done:
		return errExited
	case <-ctx.Done():
		return ctx.Err()
	}
}

// notify sends a notification.
func (c *conn) notify(method string, params any) error {
	return c.send(message{Method: method}, params)
}

func (c *conn) answer(id json.RawMessage, result any, refusal *rpcError) {
	m := message{ID: id, Error: refusal}
	if refusal == nil {
		raw, err := json.Marshal(result)
		if err != nil {
			m.Error = &rpcError{Code: -32603, Message: "the client cannot encode its answer"}
		} else {
			m.Result = raw
		}
	}
	_ = c.send(m, nil)
}

func (c *conn) send(m message, params any) error {
	m.JSONRPC = "2.0"
	if params != nil {
		raw, err := json.Marshal(params)
		if err != nil {
			return err
		}
		m.Params = raw
	}
	line, err := json.Marshal(m)
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if _, err := c.w.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("write to the agent: %w", err)
	}

	return nil
}
