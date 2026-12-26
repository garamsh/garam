package screen

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"sync"
)

// cdp is a client of the DevTools protocol over the browser's pipe: JSON messages, each ended by a NUL.
type cdp struct {
	rw    io.ReadWriteCloser
	event func(session, method string, params json.RawMessage)

	mu      sync.Mutex // guards next, pending and writes
	next    int
	pending map[int]chan cdpAnswer
	done    chan struct{}
	err     error
}

type cdpAnswer struct {
	result json.RawMessage
	err    error
}

type cdpMessage struct {
	ID        int             `json:"id"`
	SessionID string          `json:"sessionId,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// newCDP is a client over rw that reads nothing until read. event is handed each event of the browser in the
// order the browser told them, and holds up what comes after, so it calls the browser on a goroutine of its own.
func newCDP(rw io.ReadWriteCloser, event func(session, method string, params json.RawMessage)) *cdp {
	// The answers of a browser that another drove before are told apart by their numbers.
	return &cdp{rw: rw, event: event, next: rand.IntN(1 << 30), pending: map[int]chan cdpAnswer{}, done: make(chan struct{})} //nolint:gosec // no secret
}

func (c *cdp) read() {
	reader := bufio.NewReaderSize(c.rw, 1<<20)
	var err error
	for {
		var line []byte
		if line, err = reader.ReadBytes(0); err != nil {
			break
		}
		var m cdpMessage
		if json.Unmarshal(line[:len(line)-1], &m) != nil {
			continue
		}
		if m.Method != "" {
			if c.event != nil {
				c.event(m.SessionID, m.Method, m.Params)
			}
			continue
		}
		c.mu.Lock()
		ch := c.pending[m.ID]
		delete(c.pending, m.ID)
		c.mu.Unlock()
		if ch == nil {
			continue
		}
		if m.Error != nil {
			ch <- cdpAnswer{err: fmt.Errorf("%d: %s", m.Error.Code, m.Error.Message)}
		} else {
			ch <- cdpAnswer{result: m.Result}
		}
	}
	c.mu.Lock()
	c.err = err
	for id, ch := range c.pending {
		ch <- cdpAnswer{err: errors.New("the browser's pipe ended")}
		delete(c.pending, id)
	}
	c.mu.Unlock()
	close(c.done)
}

// call runs one command, in session where it is not empty, and reads its result into out where that is not nil.
func (c *cdp) call(ctx context.Context, session, method string, params, out any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	ch := make(chan cdpAnswer, 1)
	c.mu.Lock()
	select {
	case <-c.done:
		c.mu.Unlock()
		return errors.New("the browser's pipe ended")
	default:
	}
	c.next++
	id := c.next
	c.pending[id] = ch
	msg, _ := json.Marshal(cdpMessage{ID: id, SessionID: session, Method: method, Params: raw})
	_, err = c.rw.Write(append(msg, 0))
	c.mu.Unlock()
	if err != nil {
		return err
	}
	select {
	case a := <-ch:
		if a.err != nil {
			return fmt.Errorf("%s: %w", method, a.err)
		}
		if out != nil {
			return json.Unmarshal(a.result, out)
		}
		return nil
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return ctx.Err()
	}
}

func (c *cdp) close() error { return c.rw.Close() }
