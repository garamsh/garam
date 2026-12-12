package participant

import (
	"context"
	"sync"
)

// turns orders the changes of one bot that wait for the daemon: a bot
// changes by one at a time, so the hub keeps what the daemon was given
// in the order it was given, and a change reads the bot once the
// changes before it have ended. The repository lock cannot do this, as
// it is not held while the daemon waits.
type turns struct {
	mu   sync.Mutex
	held map[string]chan struct{}
}

// take waits for the turn of the bot id and answers its end. Where ctx
// ends first it answers ctx's error.
func (t *turns) take(ctx context.Context, id string) (end func(), err error) {
	t.mu.Lock()
	if t.held == nil {
		t.held = map[string]chan struct{}{}
	}
	turn, ok := t.held[id]
	if !ok {
		turn = make(chan struct{}, 1)
		t.held[id] = turn
	}
	t.mu.Unlock()
	select {
	case turn <- struct{}{}:
		return func() { <-turn }, nil
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}
