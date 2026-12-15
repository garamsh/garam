package automation

import (
	"context"
	"errors"
	"fmt"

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
// sends it, recording in its status why a send failed or that it did
// not. The claim reads the automation again, so a change made since the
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
		r.Since, r.Status.LastFiredAt, claimed = due, &now, true
		return true
	})
	// One removed since the list is not due.
	if errors.Is(err, ErrUnknown) {
		return nil
	}
	if err != nil || !claimed {
		return err
	}
	// The owner's chat starts a wake chain at depth 0, and its task is
	// held to the automation's allow list.
	_, sendErr := s.sender.Send(ctx, message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: r.Spec.Bot, Body: r.Instruction,
		Automation: r.ID,
	})
	reason := ""
	if sendErr != nil {
		reason = sendErr.Error()
	}
	if reason != r.Status.Error {
		_, err = s.repository.Update(ctx, id, func(r *Resource) bool {
			r.Status.Error = reason
			return true
		})
		if errors.Is(err, ErrUnknown) {
			err = nil
		}
	}
	return errors.Join(sendErr, err)
}
