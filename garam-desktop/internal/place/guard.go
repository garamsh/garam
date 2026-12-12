package place

import (
	"context"
	"sync"

	"github.com/garamsh/garam/lib/errorx"
)

// ErrBotBusy is a change asked of a Bot that is being deleted or is
// already stopping for a stop of someone else's, which the change would
// undo by starting the Bot again.
var ErrBotBusy = errorx.New(errorx.KindFailedPrecondition,
	"the bot is stopping or being deleted: change it once it has stopped, or start it first")

// guard orders the changes of one Bot: they run one at a time, each on
// the Bot the one before left, and a delete in wait is not undone by one.
type guard struct {
	mu       sync.Mutex
	turns    map[string]chan struct{}
	deleting map[string]int
}

// turn waits until no other change of the Bot name runs, or ctx ends,
// and answers the function that ends the turn.
func (g *guard) turn(ctx context.Context, name string) (func(), error) {
	for {
		g.mu.Lock()
		held, busy := g.turns[name]
		if !busy {
			if g.turns == nil {
				g.turns = map[string]chan struct{}{}
			}
			done := make(chan struct{})
			g.turns[name] = done
			g.mu.Unlock()
			return func() {
				g.mu.Lock()
				delete(g.turns, name)
				g.mu.Unlock()
				close(done)
			}, nil
		}
		g.mu.Unlock()
		select {
		case <-held:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// deletes marks the Bot name as waiting to be deleted, and answers the
// function that clears the mark.
func (g *guard) deletes(name string) func() {
	g.mu.Lock()
	if g.deleting == nil {
		g.deleting = map[string]int{}
	}
	g.deleting[name]++
	g.mu.Unlock()
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.deleting[name]--; g.deleting[name] <= 0 {
			delete(g.deleting, name)
		}
	}
}

// isDeleting reports whether the Bot name waits to be deleted.
func (g *guard) isDeleting(name string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.deleting[name] > 0
}
