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
// A message is done with before its task's end is reported, and for an Inbox that removes it. A Mailbox
// cannot commit it then: garam acknowledges only by the cursor of a poll, which goes on to take a
// message. So the last message done while the flag is set is acknowledged once polling resumes, and
// where the process ends first, as a stop after the current task ends it, garam hands it out again and
// its task runs a second time.
type Drain struct {
	mu      sync.Mutex
	set     bool
	changed chan struct{}
	// resume is the message taken though the flag is set, empty for none, until the time until, zero before
	// a source was asked for it. done is the last message done with, which is not resumed.
	resume, done string
	until        time.Time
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
// While the flag is set and there is a message to resume, source is asked for that one: another that it
// answers is kept until the flag is clear. One that does not come in time is given up, and unheld is told.
func (d *Drain) next(ctx context.Context, source MessageSource, unheld func(message string)) (Message, error) {
	var kept *Message
	for {
		now := d.state()
		if !now.set && kept != nil {
			return *kept, nil
		}
		if kept != nil || now.set && now.resume == "" {
			select {
			case <-now.changed:
			case <-now.late:
				d.finished(now.resume)
				unheld(now.resume)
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
		m, err := source.Next(call)
		drained := call.Err() != nil && ctx.Err() == nil
		cancel()
		<-watched
		if err == nil && (!now.set || m.ID == now.resume) {
			return m, nil
		}
		if late {
			d.finished(now.resume)
			unheld(now.resume)
		}
		if err == nil {
			kept = &m
			continue
		}
		if !drained {
			return m, err
		}
	}
}
