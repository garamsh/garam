package bot

import (
	"context"
	"errors"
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

// workAsked is how often the source is asked whether what nobody typed may go on.
const workAsked = 30 * time.Second

// TakesWork is whether the Bot runs what nobody typed: where each run has a way of its own, by which it
// reaches what its work may, and not on Adam's body, whose brain takes what it is given as a person's own
// words (ADR 0153). It is read while the driver waits for its next message.
func (d *Driver) TakesWork() bool { return d.endsRuns() && d.info.Harness != bodyHarness }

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

// workOver is whether the source says that the current message, which the engine runs, may not go on. A
// source that does not answer is asked again at the next time.
func (d *Driver) workOver(ctx context.Context) bool {
	source, ok := d.cfg.Messages.(beginner)
	if !ok || d.workStopped || d.cfg.Now().Before(d.workAsked.Add(workAsked)) {
		return d.workStopped
	}
	d.workAsked = d.cfg.Now()
	may, err := source.Begin(ctx, *d.current)
	if err != nil {
		d.cfg.Logger.Warn("whether the work may go on is not known; asking again", "task", d.current.ID, "error", err)
		return false
	}
	d.workStopped = !may
	return d.workStopped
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

// stopLeft ends the work that a process before this one left in the session. The source hands it out no
// more, so nobody would read its end, and the next message would wait for it.
func (d *Driver) stopLeft(ctx context.Context) error {
	var session agent.Session
	if _, err := d.client.call(ctx, http.MethodGet, "sessions/"+sessionID, nil, &session); err != nil {
		return err
	}
	if session.Task == d.run || !strings.HasPrefix(session.Task, workTask) {
		return nil
	}
	d.cfg.Logger.Warn("work that a process before this one left is ended", "task", session.Task)
	_, err := d.client.call(ctx, http.MethodPost, "sessions/"+sessionID+"/tasks/"+session.Task+"/stop", nil, nil)
	var refused *adapterRefusal
	if errors.As(err, &refused) && refused.Code == agent.CodeNotFound {
		return nil
	}
	return err
}
