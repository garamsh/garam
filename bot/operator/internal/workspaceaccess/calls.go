package workspaceaccess

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// callsTimeout is how long the end of a Bot's engine waits in one pass for the calls in hand.
const callsTimeout = 2 * time.Second

// calls are the calls of each Bot, by its UID, that are served now.
type calls struct {
	mu   sync.Mutex
	open map[string]map[chan struct{}]bool
}

func newCalls() *calls { return &calls{open: map[string]map[chan struct{}]bool{}} }

// begin takes note of a call of the Bot of uid, and answers what ends it.
func (c *calls) begin(uid string) (end func()) {
	call := make(chan struct{})
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.open[uid] == nil {
		c.open[uid] = map[chan struct{}]bool{}
	}
	c.open[uid][call] = true

	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		close(call)
		if delete(c.open[uid], call); len(c.open[uid]) == 0 {
			delete(c.open, uid)
		}
	}
}

// wait waits until the calls of the Bot of uid that are in hand now have ended, for callsTimeout at most. One that
// begins later is waited for by none.
func (c *calls) wait(ctx context.Context, uid string) error {
	c.mu.Lock()
	inHand := make([]chan struct{}, 0, len(c.open[uid]))
	for call := range c.open[uid] {
		inHand = append(inHand, call)
	}
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, callsTimeout)
	defer cancel()
	for _, call := range inHand {
		select {
		case <-call:
		case <-ctx.Done():
			return fmt.Errorf("a call of the Bot's process has not ended: %w", ctx.Err())
		}
	}

	return nil
}
