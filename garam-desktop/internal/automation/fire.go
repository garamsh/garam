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

// Fire implements Service.
func (s *service) Fire(ctx context.Context) error {
	return s.pass(ctx, false, s.fire)
}

// FireGitHub implements Service.
func (s *service) FireGitHub(ctx context.Context) error {
	return s.pass(ctx, true, s.fireGitHub)
}

// pass has one act on each automation that is on, of GitHub's or not as
// github says. One automation's failure does not hold up another's
// firing.
func (s *service) pass(
	ctx context.Context, github bool, one func(context.Context, Resource) error,
) error {
	held, err := s.sender.StopSwitch(ctx)
	if err != nil || held.On {
		return err
	}
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, r := range all {
		// One turned off, or whose file cannot be read, is not due.
		if !r.Spec.On || (r.Spec.GitHub != nil) != github {
			continue
		}
		if err := one(ctx, r); err != nil {
			failed = append(failed, errorx.Wrap(err, fmt.Sprintf("fire the automation %s to %s", r.ID, r.Spec.Bot)))
		}
	}
	return errors.Join(failed...)
}

// dueAfter answers the instant after which a time of r's schedule is
// still to be fired: its Since, or where later the time the stop switch
// was last turned off, so that what passed while the owner stopped all
// is skipped.
func dueAfter(r Resource, held message.StopSwitch) time.Time {
	if held.ReleasedAt.After(r.Since) {
		return held.ReleasedAt
	}
	return r.Since
}

// fire claims the automation's due time, where it has one, and then
// sends it. The claim reads the automation again, so a change made since the
// list counts, and another process claims no due time twice. One that
// must wait is not claimed, so the due times that pass meanwhile are one
// firing (ADR-0450 decision 3).
func (s *service) fire(ctx context.Context, listed Resource) error {
	if waits, err := s.mustWait(ctx, listed); err != nil || waits {
		return err
	}
	held, err := s.sender.StopSwitch(ctx)
	if err != nil {
		return err
	}
	id, claimed := listed.ID, false
	var before, claim time.Time
	r, err := s.repository.Update(ctx, id, func(r *Resource) bool {
		if !r.Spec.On || r.Spec.Schedule == nil {
			return false
		}
		now := s.now()
		due, ok := r.Spec.Schedule.due(dueAfter(*r, held), now)
		if !ok {
			return false
		}
		if !r.Spec.When.Wakes(ScheduleEvent(*r, due)) {
			return false
		}
		before, claim = r.Since, due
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
	if err := s.send(ctx, r); !errors.Is(err, message.ErrStopped) {
		return err
	}
	// The switch was turned on since Fire read it, so it stays due.
	_, err = s.repository.Update(ctx, id, func(r *Resource) bool {
		if !r.Since.Equal(claim) {
			return false
		}
		r.Since = before
		return true
	})
	if errors.Is(err, ErrUnknown) {
		return nil
	}
	return err
}

// mustWait says whether r is due and may not be sent yet: the task of
// an earlier firing has not ended, or its bot was given a model key its
// engine does not run on yet, as a daemon that just started knows once
// the bot's workspace is asked for.
func (s *service) mustWait(ctx context.Context, r Resource) (bool, error) {
	if r.Spec.Schedule == nil {
		return false, nil
	}
	held, err := s.sender.StopSwitch(ctx)
	if err != nil {
		return false, err
	}
	if _, due := r.Spec.Schedule.due(dueAfter(r, held), s.now()); !due {
		return false, nil
	}
	unended, err := s.sender.Unended(ctx, r.ID)
	if err != nil || unended {
		return unended, err
	}
	// A sign-in that cannot be read is left to send, which records it.
	if runs, err := s.engines.RunsUnattended(ctx, r.Spec.Bot); err != nil || runs {
		return false, nil
	}
	return s.engines.GivenKey(ctx, r.Spec.Bot)
}

// waitsForKey says whether bot was given a model key its engine does
// not run on yet. Until it is started again it would run on the login
// the key was given in place of.
func (s *service) waitsForKey(ctx context.Context, bot string) (bool, error) {
	runs, err := s.engines.RunsUnattended(ctx, bot)
	if err != nil {
		return false, errorx.Wrap(err, "read how the bot signs in")
	}
	if runs {
		return false, nil
	}
	given, err := s.engines.GivenKey(ctx, bot)
	if err != nil {
		return false, errorx.Wrap(err, "read whether the bot was given a key")
	}
	return given, nil
}

// send chats r's instruction to its bot as the owner, in a task marked
// as r's, and sends nothing to a bot that waits to be started on the
// key it was given. It records in r's status when it fired and why the
// send failed, or that it did not. The owner's chat starts a wake chain
// at depth 0, and its task is held to the automation's allow list.
func (s *service) send(ctx context.Context, r Resource) error {
	waits, err := s.waitsForKey(ctx, r.Spec.Bot)
	if err != nil {
		return errors.Join(err, s.record(ctx, r.ID, nil, err.Error()))
	}
	if waits {
		return nil
	}
	lacks, err := s.engines.LacksModel(ctx, r.Spec.Bot)
	if err != nil {
		err = errorx.Wrap(err, "read whether the bot's key allows its model")
		return errors.Join(err, s.record(ctx, r.ID, nil, err.Error()))
	}
	if lacks {
		return s.record(ctx, r.ID, nil, ReasonModel)
	}
	now := s.now()
	_, sendErr := s.sender.Send(ctx, message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: r.Spec.Bot, Body: r.Instruction,
		Automation: r.ID,
	})
	if errors.Is(sendErr, message.ErrStopped) {
		return sendErr
	}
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
