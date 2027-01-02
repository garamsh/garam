package bottool

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
)

const (
	// transferLimit is how long the daemon may take over a fetch or a push.
	transferLimit = 30 * time.Minute
	// answerRoom is left of a call's time for its answer to arrive in.
	answerRoom = 15 * time.Second
	// letGoIn is how long the end of a turn waits for its transfers to
	// come back.
	letGoIn = 10 * time.Second
)

const (
	stillGoing = "It is still going on and has not failed. Make the same call again to get its answer."
	turnOver   = "Nothing was fetched or pushed: this task has ended or is being stopped."
	closing    = "Nothing was fetched or pushed: garam is closing."
)

// transfers are by the bot, the turn and what was asked.
type transfers struct {
	mu     sync.Mutex
	byID   map[string]*transfer
	closed bool
}

type transfer struct {
	task   string
	done   chan struct{}
	answer Answer
	stop   context.CancelFunc
}

// EndTransfers implements Service.
func (s *service) EndTransfers(task string) {
	s.transfers.end(func(t *transfer) bool { return t.task == task }, false)
}

// Close implements Service.
func (s *service) Close() {
	s.transfers.end(func(*transfer) bool { return true }, true)
}

// standing says whether c's turn is in hand and nobody asked to stop it.
func (s *service) standing(ctx context.Context, c Call) (bool, error) {
	m, ok, err := s.messages.InHandOf(ctx, c.Bot)
	if err != nil || !ok || m.ID != c.Task {
		return false, err
	}
	asked, err := s.messages.StopAsked(ctx, c.Task)
	return !asked, err
}

// carried is do's answer, which outlasts the time a call has: a call that
// runs out of it is told to be made again, and that one waits for the same
// do. A call that is cancelled stops it, and so do the end of the turn,
// its stop and Close.
func (s *service) carried(ctx context.Context, c Call, do func(context.Context) Answer) Answer {
	id, t := s.transfers.join(ctx, c, func(run context.Context) Answer {
		// Looked once the transfer can be ended, so that a turn over
		// before it was kept starts none.
		stands, err := s.standing(run, c)
		switch {
		case err != nil:
			return failed(err.Error())
		case !stands:
			return failed(turnOver)
		}
		return do(run)
	})
	if t == nil {
		return failed(closing)
	}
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

// join is the transfer c asks for, begun where none is on its way, and
// nil once closed.
func (ts *transfers) join(ctx context.Context, c Call, do func(context.Context) Answer) (string, *transfer) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.closed {
		return "", nil
	}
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
	t := &transfer{task: c.Task, done: make(chan struct{}), stop: stop}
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

// end stops the transfers ended names and waits for them to come back,
// and begins none after it where closed.
func (ts *transfers) end(ended func(*transfer) bool, closed bool) {
	ts.mu.Lock()
	ts.closed = ts.closed || closed
	var stopped []*transfer
	for id, t := range ts.byID {
		if ended(t) {
			t.stop()
			delete(ts.byID, id)
			stopped = append(stopped, t)
		}
	}
	ts.mu.Unlock()
	late := time.After(letGoIn)
	for _, t := range stopped {
		select {
		case <-t.done:
		case <-late:
			slog.Warn("a fetch or a push did not come back as its turn ended", "task", t.task)
			return
		}
	}
}

func (ts *transfers) drop(id string, t *transfer) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.byID[id] == t {
		delete(ts.byID, id)
	}
}
