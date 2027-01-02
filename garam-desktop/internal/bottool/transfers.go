package bottool

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	// transferLimit is how long the daemon may take over a fetch or a push.
	transferLimit = 30 * time.Minute
	// answerRoom is left of a call's time for its answer to arrive in.
	answerRoom = 15 * time.Second
)

const stillGoing = "It is still going on and has not failed. Make the same call again to get its answer."

// transfers are by the bot, the turn and what was asked.
type transfers struct {
	mu   sync.Mutex
	byID map[string]*transfer
}

type transfer struct {
	done   chan struct{}
	answer Answer
	stop   context.CancelFunc
}

// carried is do's answer, which outlasts the time a call has: a call that
// runs out of it is told to be made again, and that one waits for the same
// do. A call that is cancelled stops it.
func (s *service) carried(ctx context.Context, c Call, do func(context.Context) Answer) Answer {
	id, t := s.transfers.join(ctx, c, do)
	var late <-chan time.Time
	if deadline, ok := ctx.Deadline(); ok {
		timer := time.NewTimer(time.Until(deadline) - answerRoom)
		defer timer.Stop()
		late = timer.C
	}
	select {
	case <-t.done:
		s.transfers.drop(id, t)
		return t.answer
	case <-late:
		return unsettled(failed(stillGoing))
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.Canceled) {
			t.stop()
			s.transfers.drop(id, t)
		}
		return unsettled(failed(stillGoing))
	}
}

// join is the transfer c asks for, begun where none is on its way.
func (ts *transfers) join(ctx context.Context, c Call, do func(context.Context) Answer) (string, *transfer) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	turn := c.Bot + "\x00" + c.Task + "\x00"
	id := turn + c.Name + "\x00" + string(c.Arguments)
	if t := ts.byID[id]; t != nil {
		return id, t
	}
	// What an earlier turn never asked for again is not kept.
	for other, t := range ts.byID {
		if strings.HasPrefix(other, c.Bot+"\x00") && !strings.HasPrefix(other, turn) {
			select {
			case <-t.done:
				delete(ts.byID, other)
			default:
			}
		}
	}
	run, stop := context.WithTimeout(context.WithoutCancel(ctx), transferLimit)
	t := &transfer{done: make(chan struct{}), stop: stop}
	if ts.byID == nil {
		ts.byID = map[string]*transfer{}
	}
	ts.byID[id] = t
	go func() {
		defer close(t.done)
		defer stop()
		t.answer = do(run)
	}()
	return id, t
}

func (ts *transfers) drop(id string, t *transfer) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.byID[id] == t {
		delete(ts.byID, id)
	}
}
