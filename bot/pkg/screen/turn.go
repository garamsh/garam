package screen

import (
	"context"
	"net/http"
)

// Several Bots may work one Manager's targets: a Bot and its chats have one browser, which one turn holds
// at a time (interface 12's SCREEN-13).

// Caller is the Bot whose calls a handler serves (Manager.HandlerFor).
type Caller struct{ Bot, UID string }

type callerKey struct{}

// CallerOf is the Bot the call of ctx is from, where its handler named one.
func CallerOf(ctx context.Context) (Caller, bool) {
	c, ok := ctx.Value(callerKey{}).(Caller)

	return c, ok
}

// Turn is the turn that holds the targets: the Bot whose it is, and the name of its task.
type Turn struct{ UID, Task string }

// Shared is a Source whose targets one turn holds at a time.
type Shared interface {
	// Take has the turn of the call of ctx hold the targets, and answers false where another's holds them.
	// A turn holds them until it ends, and past that while inHand says that a call of theirs is.
	Take(ctx context.Context, inHand bool) (Turn, bool)
}

// Driven is a Target that is told whose turn drives it, before that turn's call reaches it.
type Driven interface {
	DrivenBy(turn Turn) error
}

// HandlerFor is Handler for the calls of one of the Bots that share the targets.
func (m *Manager) HandlerFor(caller Caller) http.Handler { return m.handler(&caller) }

// take has the turn of the call hold the targets, where the source has several share them. m.mu is held.
func (m *Manager) take(ctx context.Context) (Turn, bool, error) {
	s, ok := m.src.(Shared)
	if !ok {
		return Turn{}, false, nil
	}
	inHand := false
	for _, r := range m.running {
		inHand = inHand || len(r.calls) > 0
	}
	turn, ok := s.Take(ctx, inHand)
	if !ok {
		return Turn{}, false, refuse(CodeInUse, "another chat of this bot is using the screen, and holds it until its turn ends. "+
			"Go on with what needs no screen, or say so to the owner.")
	}

	return turn, true, nil
}

// drive tells the running target whose turn's call comes. What another turn read of its pages is void for this
// one. m.mu is held.
func (r *running) drive(turn Turn) error {
	if d, ok := r.target.(Driven); ok {
		if err := d.DrivenBy(turn); err != nil {
			return err
		}
	}
	if r.driver != (Turn{}) && r.driver != turn {
		r.refs, r.current = map[string]map[string]int64{}, ""
	}
	r.driver = turn

	return nil
}
