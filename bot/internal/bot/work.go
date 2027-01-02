package bot

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// beginner is a source of messages that nobody typed, which has to be asked before the engine starts on
// one and hands out none again that began (garam ADR-0481 decision 15). It answers true at once for any
// other message.
type beginner interface {
	// Begin says that the engine is about to start on m and answers whether it may. Called again of one
	// that began, it answers whether it may go on.
	Begin(ctx context.Context, m Message) (bool, error)
	// Leave lets go of m, which has not begun or was cut off, with no answer.
	Leave(m Message)
}

const (
	// workAsked is how often the source is asked whether what nobody typed may go on.
	workAsked = 30 * time.Second
	// workAskLimit bounds that question, for no event of the run is read while it waits.
	workAskLimit = 5 * time.Second
)

// TakesWork is whether the Bot runs what nobody typed: where each run has a way of its own, by which it
// reaches what its work may. A body's adapter before 0.24.0 cannot be told that nobody typed it, and takes
// none (ADR 0160). It is read while the driver waits for its next message.
func (d *Driver) TakesWork() bool {
	return d.endsRuns() && (d.info.Harness != bodyHarness || d.namesOrigins())
}

// mayBegin asks the source whether the engine may start on the current message, whose run has its way.
// Where the source does not answer, the message is held with its way and asked of again.
func (d *Driver) mayBegin(ctx context.Context) (bool, error) {
	source, ok := d.cfg.Messages.(beginner)
	if !ok {
		return true, nil
	}
	may, err := source.Begin(ctx, *d.current)
	if err != nil {
		d.setReason(ReasonSourceUnavailable)
		return false, &messageUnavailable{what: "beginning", err: err}
	}
	d.workAsked = d.cfg.Now()
	return may, nil
}

// workOver is whether the source says that the current message, which the engine was given, may not go on.
// A source that does not answer is asked again at the next time. It is asked nothing of a message that the
// engine was not given: asked, garam would take it for begun.
func (d *Driver) workOver(ctx context.Context) bool {
	source, ok := d.cfg.Messages.(beginner)
	if !ok || !d.handed || d.workStopped || d.cfg.Now().Before(d.workAsked.Add(workAsked)) {
		return d.workStopped
	}
	d.workAsked = d.cfg.Now()
	ctx, cancel := context.WithTimeout(ctx, workAskLimit)
	defer cancel()
	may, err := source.Begin(ctx, *d.current)
	if err != nil {
		d.cfg.Logger.Warn("whether the work may go on is not known; asking again", "task", d.current.ID, "error", err)
		return false
	}
	d.workStopped = !may
	return d.workStopped
}

// eventsWait is how many seconds a read of the session's events waits for one: of a run that nobody typed no
// longer than until the source is asked of it next, which happens between two reads.
func (d *Driver) eventsWait() int {
	turn, ok := d.current.Content.(Chat)
	if _, asks := d.cfg.Messages.(beginner); !asks || !ok || !turn.byItself() || !d.handed || d.workStopped {
		return agent.MaxWait
	}
	left := d.workAsked.Add(workAsked).Sub(d.cfg.Now())
	return min(max(int(math.Ceil(left.Seconds())), 1), agent.MaxWait)
}

// cutOff is whether the current message's work was handed to the engine in a session that is there no
// more. A person's message runs again then, and what nobody typed does not: it may have acted.
func (d *Driver) cutOff() bool {
	turn, ok := d.current.Content.(Chat)
	return ok && turn.byItself() && d.handed
}

// leave lets go of the current message without an end: the source hands it out again or says that it was
// cut off.
func (d *Driver) leave(ctx context.Context) error {
	d.cfg.Place.EndRun(ctx)
	if source, ok := d.cfg.Messages.(beginner); ok {
		source.Leave(*d.current)
	}
	d.letGo(agent.OutcomeStopped)
	return nil
}

// workOnTheWrongAdapter is whether the current message is one that nobody typed and the adapter is no longer
// one whose runs have ways: it was replaced since the source was asked for the message.
func (d *Driver) workOnTheWrongAdapter() bool {
	turn, ok := d.current.Content.(Chat)
	return ok && turn.byItself() && !d.TakesWork()
}

// stopLeft ends the work that a process before this one left in the session, and the way it had. The source
// hands it out no more, so nobody would read its end, and the next message would wait for it. Only garam's
// chat hands out such work, and no other turn of it has a name that begins as work's does.
func (d *Driver) stopLeft(ctx context.Context) error {
	if _, ok := d.cfg.Messages.(beginner); !ok {
		return nil
	}
	var session agent.Session
	if _, err := d.client.call(ctx, http.MethodGet, "sessions/"+sessionID, nil, &session); err != nil {
		return err
	}
	if session.Task == d.run || !strings.HasPrefix(session.Task, workTask) {
		return nil
	}
	d.cfg.Logger.Warn("work that a process before this one left is ended", "task", session.Task)
	d.cfg.Place.EndRun(ctx)
	_, err := d.client.call(ctx, http.MethodPost, "sessions/"+sessionID+"/tasks/"+session.Task+"/stop", nil, nil)
	var refused *adapterRefusal
	if errors.As(err, &refused) && refused.Code == agent.CodeNotFound {
		return nil
	}
	return err
}
