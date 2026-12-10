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
	for _, a := range all {
		if err := s.fire(ctx, a.ID); err != nil {
			failed = append(failed, errorx.Wrap(err, fmt.Sprintf("fire the automation %s to %s", a.ID, a.Bot)))
		}
	}
	return errors.Join(failed...)
}

// fire claims the automation's due time, where it has one, and then
// sends it. The claim reads the automation again, so a change made since
// the list counts, and another process claims no due time twice.
func (s *service) fire(ctx context.Context, id string) error {
	claimed := false
	a, err := s.repository.Update(ctx, id, func(a *Automation) bool {
		if !a.On {
			return false
		}
		now := s.now()
		due, ok := a.Schedule.due(a.Since, now)
		if ok {
			a.Since, a.LastFiredAt, claimed = due, &now, true
		}
		return ok
	})
	// One removed since the list is not due.
	if errors.Is(err, ErrUnknown) {
		return nil
	}
	if err != nil || !claimed {
		return err
	}
	// The owner's chat starts a wake chain at depth 0.
	_, err = s.sender.Send(ctx, message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: a.Bot, Body: a.Text,
	})
	return err
}
