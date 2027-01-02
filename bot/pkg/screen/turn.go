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

// Turn is the turn that holds the targets: the Bot whose it is, by name and identity, and the name of its task.
type Turn struct {
	Bot  string `json:"bot,omitempty"`
	UID  string `json:"uid,omitempty"`
	Task string `json:"task,omitempty"`
}

// Shared is a Source whose targets one turn holds at a time.
type Shared interface {
	// Take has the turn of the call of ctx hold the targets, and answers false where another's holds them.
	// A turn holds them until it ends, and past that while inHand says that a call of theirs is. release gives up
	// a hold that this call took, for a call that goes on to use none of them.
	Take(ctx context.Context, inHand bool) (turn Turn, release func(), ok bool)
	// Over reports whether turn has ended.
	Over(turn Turn) bool
}

// Driven is a Target that is told whose turn drives it, before that turn's call reaches it.
type Driven interface {
	DrivenBy(turn Turn) error
}

// HandlerFor is Handler for the calls of one of the Bots that share the targets.
func (m *Manager) HandlerFor(caller Caller) http.Handler { return m.handler(&caller) }

// take has the turn of the call hold the targets, where the source has several share them. m.mu is held.
func (m *Manager) take(ctx context.Context) (Turn, func(), error) {
	s, ok := m.src.(Shared)
	if !ok {
		return Turn{}, func() {}, nil
	}
	inHand := false
	for _, r := range m.running {
		inHand = inHand || len(r.calls) > 0
	}
	turn, release, ok := s.Take(ctx, inHand)
	if !ok {
		return Turn{}, nil, refuse(CodeInUse, "another chat of this bot is using the screen, and holds it until its turn ends. "+
			"Go on with what needs no screen, or say so to the owner.")
	}

	return turn, release, nil
}

// cancelOver cancels the calls in hand whose turn is over, which a call cut short can be long after it, and
// answers what is closed as each ends.
func (m *Manager) cancelOver() []<-chan struct{} {
	s, ok := m.src.(Shared)
	if !ok {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var ending []<-chan struct{}
	for _, r := range m.running {
		for call := range r.calls {
			if s.Over(call.turn) {
				call.cancel()
				ending = append(ending, call.done)
			}
		}
	}

	return ending
}

// reclaim is cancelOver, and returns once those calls have ended.
func (m *Manager) reclaim(ctx context.Context) error {
	for _, done := range m.cancelOver() {
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	return nil
}

// drive tells the running target whose turn's call comes. What another turn read of its pages is void for this
// one, and another Bot's names its tab before it goes on in one. m.mu is held.
func (r *running) drive(turn Turn) error {
	if d, ok := r.target.(Driven); ok {
		if err := d.DrivenBy(turn); err != nil {
			return err
		}
	}
	if r.driver != (Turn{}) && r.driver != turn {
		r.refs = map[string]map[string]int64{}
		if r.driver.UID != turn.UID {
			r.current, r.foreign = "", true
		}
	}
	r.driver = turn

	return nil
}
