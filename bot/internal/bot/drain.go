package bot

import (
	"context"
	"sync"
	"time"
)

// Drain is a Bot's flag to stop after the task in hand. While it is set the driver takes no new
// message, and the task in hand runs to its end; clearing it resumes. The one message it takes all the same
// is the one of the task in hand, where another driver took it before (Resume). The zero value is clear, and
// a Drain is safe for use by several goroutines.
//
// A message is done with before its task's end is reported, and for an Inbox that removes it. A ChatSource's
// is done with by its answer (garam-server ADR-0486). One whose answer garam did not take is acknowledged
// by the next poll, so where the process ends before that, as a stop after the current task ends it, garam
// hands it out again and its task runs a second time.
type Drain struct {
	mu      sync.Mutex
	set     bool
	changed chan struct{}
	// resume is the message taken though the flag is set, empty for none, until the time until, zero before
	// a source was asked for it. done is the last message done with, which is not resumed.
	resume, done string
	until        time.Time
	// asks asks the source for that message. next alone uses it.
	asks resumer
	// inHand is whether the driver has a message that is not done with, or a call that may bring one.
	inHand bool
}

// resumeWait is how long a source is asked for the message to resume: garam hands one out again only once
// the time it gave the driver before is over.
const resumeWait = 5 * time.Minute

// Resume names the message of the task in hand, empty for none. A driver that comes after the one that took it
// takes it though the flag is set.
func (d *Drain) Resume(message string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if message != "" && message == d.done || d.resume == message {
		return
	}
	d.resume, d.until = message, time.Time{}
	d.notify()
}

// finished has the message not resumed any more.
func (d *Drain) finished(message string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.done = message
	if d.resume == message && message != "" {
		d.resume = ""
		d.notify()
	}
	d.hold(false)
}

// hold says whether a message is in hand. d.mu is held.
func (d *Drain) hold(inHand bool) {
	if d.inHand == inHand {
		return
	}
	d.inHand = inHand
	if !inHand {
		d.notify()
	}
}

// holds is hold for a caller that does not hold d.mu.
func (d *Drain) holds(inHand bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.hold(inHand)
}

// outlasting is a context that ends after ctx: once ctx has ended the flag is set, and the context ends when no
// message is in hand any more, at the latest after most. Its CancelFunc ends it at once.
func (d *Drain) outlasting(ctx context.Context, most time.Duration) (context.Context, context.CancelFunc) {
	longer, end := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() {
		d.Set(true)
		bounded, done := context.WithTimeout(longer, most)
		defer done()
		d.settle(bounded)
		end()
	})

	return longer, func() {
		stop()
		end()
	}
}

// settle waits until no message is in hand, or until ctx ends.
func (d *Drain) settle(ctx context.Context) {
	for {
		changed := d.state().changed
		d.mu.Lock()
		inHand := d.inHand
		d.mu.Unlock()
		if !inHand {
			return
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return
		}
	}
}

// resumes is the message to take though the flag is set, empty where it is clear or there is none.
func (d *Drain) resumes() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.set {
		return ""
	}

	return d.resume
}

// takesNew reports whether the flag is clear.
func (d *Drain) takesNew() bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	return !d.set
}

// notify tells whoever waits of a change. d.mu is held.
func (d *Drain) notify() {
	if d.changed != nil {
		close(d.changed)
		d.changed = nil
	}
}

// Set sets or clears the flag.
func (d *Drain) Set(set bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.set == set {
		return
	}
	d.set = set
	d.notify()
}

// drainState is a Drain at one time.
type drainState struct {
	set bool
	// resume is the message to take all the same, and late tells when it is waited for no longer.
	resume string
	late   <-chan time.Time
	// changed is closed at the next change.
	changed <-chan struct{}
}

func (d *Drain) state() drainState {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.stateNow()
}

// call is state for a caller that asks the source for a message next, unless the state says to ask for none: what
// it asks for may be in hand from then on.
func (d *Drain) call() drainState {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.stateNow()
	d.hold(!now.set || now.resume != "")

	return now
}

// stateNow is state. d.mu is held.
func (d *Drain) stateNow() drainState {
	if d.changed == nil {
		d.changed = make(chan struct{})
	}
	now := drainState{set: d.set, changed: d.changed}
	if d.set && d.resume != "" {
		if d.until.IsZero() {
			d.until = time.Now().Add(resumeWait)
		}
		now.resume, now.late = d.resume, time.After(time.Until(d.until))
	}

	return now
}

// next asks source for a message once the flag is clear. A call under way when the flag is set is
// ended, and made again once it is clear. A message the source answers all the same is in hand.
//
// While the flag is set and there is a message to resume, source is asked for that one (resumer). One that does
// not come in time is given up, and unheld is told.
func (d *Drain) next(ctx context.Context, source MessageSource, unheld func(message string)) (Message, error) {
	for {
		now := d.call()
		if !now.set {
			if kept := d.asks.take(); kept != nil {
				if chat, ok := source.(*ChatSource); !ok || chat.fresh(ctx, *kept) {
					return *kept, nil
				}
			}
		}
		if now.set && now.resume == "" {
			select {
			case <-now.changed:
			case <-ctx.Done():
				return Message{}, ctx.Err()
			}
			continue
		}
		call, cancel := context.WithCancel(ctx)
		watched := make(chan struct{})
		late := false
		go func() {
			defer close(watched)
			select {
			case <-now.changed:
				cancel()
			case <-now.late:
				late = true
				cancel()
			case <-call.Done():
			}
		}()
		m, err := d.ask(call, source, now)
		drained := call.Err() != nil && ctx.Err() == nil
		cancel()
		<-watched
		if err == nil {
			return m, nil
		}
		d.holds(false)
		if late {
			d.finished(now.resume)
			unheld(now.resume)
		}
		if !drained {
			return m, err
		}
	}
}

// ask makes one call of source as now says, for its next message or for the one to resume.
func (d *Drain) ask(ctx context.Context, source MessageSource, now drainState) (Message, error) {
	if !now.set {
		return source.Next(ctx)
	}
	return d.asks.next(ctx, source.Next, now.resume)
}

// resumeAgain is how long after another message a source is asked for the one to resume a second time: garam
// leaves that one for 30 seconds to the process it gave it before.
const resumeAgain = 35 * time.Second

// resumer asks a source that hands out what it chooses for one message alone. garam hands the oldest out first,
// but for one that another process was given a moment ago. A second ask takes back the message the first gave,
// and each time one is given spends one of its three: so there is one second ask, once the wanted message is
// free, and another that it gives instead is kept.
type resumer struct {
	kept  *Message
	at    time.Time // when kept came
	again bool      // the second ask was made
}

// take answers the message kept, nil for none, and forgets it.
func (r *resumer) take() *Message {
	kept := r.kept
	*r = resumer{}

	return kept
}

// next asks until the message id comes. An error leaves what it holds for the next call.
func (r *resumer) next(ctx context.Context, ask func(context.Context) (Message, error), id string) (Message, error) {
	for {
		if r.kept != nil {
			var free <-chan time.Time
			if !r.again {
				free = time.After(time.Until(r.at.Add(resumeAgain)))
			}
			select {
			case <-free:
				r.kept, r.again = nil, true
			case <-ctx.Done():
				return Message{}, ctx.Err()
			}
		}
		m, err := ask(ctx)
		if err != nil || m.ID == id {
			return m, err
		}
		r.kept, r.at = &m, time.Now()
	}
}
