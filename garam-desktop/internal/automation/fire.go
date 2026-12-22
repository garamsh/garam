package automation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// Fire implements Service. One automation's failure does not hold up
// another's firing.
func (s *service) Fire(ctx context.Context) error {
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, r := range all {
		// One turned off, or whose file cannot be read, is not due.
		if !r.Spec.On {
			continue
		}
		if err := s.fire(ctx, r.ID); err != nil {
			failed = append(failed, errorx.Wrap(err, fmt.Sprintf("fire the automation %s to %s", r.ID, r.Spec.Bot)))
		}
	}
	return errors.Join(failed...)
}

// fire claims the automation's due time, where it has one, and then
// sends it. The claim reads the automation again, so a change made since the
// list counts, and another process claims no due time twice.
func (s *service) fire(ctx context.Context, id string) error {
	claimed := false
	r, err := s.repository.Update(ctx, id, func(r *Resource) bool {
		if !r.Spec.On || r.Spec.Schedule == nil {
			return false
		}
		now := s.now()
		due, ok := r.Spec.Schedule.due(r.Since, now)
		if !ok {
			return false
		}
		if !r.Spec.When.Wakes(ScheduleEvent(*r, due)) {
			return false
		}
		r.Since, claimed = due, true
		return true
	})
	// One removed since the list is not due.
	if errors.Is(err, ErrUnknown) {
		return nil
	}
	if err != nil || !claimed {
		return err
	}
	return s.send(ctx, r, r.Instruction)
}

// send chats body to r's bot as the owner, in a task marked as r's,
// where the bot's engine runs on an API key as it is asked now, and
// otherwise sends nothing. It records in r's status when it fired and
// why the send failed, or that it did not. The owner's chat starts a
// wake chain at depth 0, and its task is held to the automation's allow
// list.
func (s *service) send(ctx context.Context, r Resource, body string) error {
	runs, err := s.engines.RunsUnattended(ctx, r.Spec.Bot)
	if err != nil {
		err = errorx.Wrap(err, "read how the bot signs in")
		return errors.Join(err, s.record(ctx, r.ID, nil, err.Error()))
	}
	if !runs {
		return nil
	}
	now := s.now()
	_, sendErr := s.sender.Send(ctx, message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: r.Spec.Bot, Body: body,
		Automation: r.ID,
	})
	reason := ""
	if sendErr != nil {
		reason = sendErr.Error()
	}
	return errors.Join(sendErr, s.record(ctx, r.ID, &now, reason))
}

// record keeps in the automation id's status why its last firing
// failed, empty for none, and when it fired where it did.
func (s *service) record(ctx context.Context, id string, fired *time.Time, reason string) error {
	_, err := s.repository.Update(ctx, id, func(r *Resource) bool {
		if fired == nil && r.Status.Error == reason {
			return false
		}
		if fired != nil {
			r.Status.LastFiredAt = fired
		}
		r.Status.Error = reason
		return true
	})
	// One removed since it fired has no status to keep.
	if errors.Is(err, ErrUnknown) {
		return nil
	}
	return err
}

// Received implements Service.
func (s *service) Received(ctx context.Context, m message.Message) error {
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	signal := MessageEvent(message.Mail{Message: m}, string(m.Standing))
	var failed []error
	for _, r := range all {
		if r.Spec.Bot != m.Recipient {
			continue
		}
		if err := s.wake(ctx, r.ID, signal, m); err != nil {
			failed = append(failed, errorx.Wrap(err, fmt.Sprintf("fire the automation %s on a message to %s", r.ID, m.Recipient)))
		}
	}
	return errors.Join(failed...)
}

// wake fires the automation id on the message m, whose signal is
// signal, where it is on and its condition holds, read again so a
// change made since the list counts.
func (s *service) wake(ctx context.Context, id string, signal Event, m message.Message) error {
	woken := false
	r, err := s.repository.Update(ctx, id, func(r *Resource) bool {
		if !r.Spec.On || r.Spec.Bot != m.Recipient || !r.Spec.When.Wakes(signal) {
			return false
		}
		woken = true
		return false
	})
	if errors.Is(err, ErrUnknown) {
		return nil
	}
	if err != nil || !woken {
		return err
	}
	return s.send(ctx, r, prompt(r.Instruction, m))
}
