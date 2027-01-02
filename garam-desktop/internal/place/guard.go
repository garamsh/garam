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

// ErrChangeCancelled is a change that was dropped by CancelChange while
// it waited for the Bot's task: nothing was changed.
var ErrChangeCancelled = errorx.New(errorx.KindCanceled,
	"the change was cancelled before it was made")

// ErrNoChange is a CancelChange for a Bot that has no change waiting.
var ErrNoChange = errorx.New(errorx.KindFailedPrecondition,
	"the bot has no change waiting for its task")

// guard orders the changes of one Bot: they run one at a time, each on
// the Bot the one before left, and a delete in wait is not undone by one.
type guard struct {
	mu       sync.Mutex
	turns    map[string]chan struct{}
	deleting map[string]int
	// waits is the cancel of the change of each Bot that waits for its
	// task to end.
	waits map[string]context.CancelCauseFunc
}

// waiting marks the Bot name as holding a change that waits for its
// task, which cancel drops, and answers the function that clears it.
func (g *guard) waiting(name string, cancel context.CancelCauseFunc) func() {
	g.mu.Lock()
	if g.waits == nil {
		g.waits = map[string]context.CancelCauseFunc{}
	}
	g.waits[name] = cancel
	g.mu.Unlock()
	return func() {
		g.mu.Lock()
		delete(g.waits, name)
		g.mu.Unlock()
	}
}

// cancelWait drops the change of the Bot name that waits, and reports
// whether there was one.
func (g *guard) cancelWait(name string) bool {
	// Held while cancel is called, so that a change that has cleared its
	// wait reads every cancel that was taken.
	g.mu.Lock()
	defer g.mu.Unlock()
	cancel, ok := g.waits[name]
	if ok {
		cancel(ErrChangeCancelled)
	}
	return ok
}

// isWaiting reports whether a change of the Bot name waits for its task.
func (g *guard) isWaiting(name string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	_, ok := g.waits[name]
	return ok
}

// turn waits until no other change of the Bot name runs, or ctx ends,
// and answers the function that ends the turn.
func (g *guard) turn(ctx context.Context, name string) (func(), error) {
	for {
		g.mu.Lock()
		held, busy := g.turns[name]
		if !busy {
			end := g.take(name)
			g.mu.Unlock()
			return end, nil
		}
		g.mu.Unlock()
		select {
		case <-held:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// tryTurn is turn for who does not wait: it answers false where another
// change of the Bot name runs.
func (g *guard) tryTurn(name string) (func(), bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, busy := g.turns[name]; busy {
		return nil, false
	}
	return g.take(name), true
}

// take holds the turn of the Bot name, which is free. g.mu is held.
func (g *guard) take(name string) func() {
	if g.turns == nil {
		g.turns = map[string]chan struct{}{}
	}
	done := make(chan struct{})
	g.turns[name] = done
	return func() {
		g.mu.Lock()
		delete(g.turns, name)
		g.mu.Unlock()
		close(done)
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
