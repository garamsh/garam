package message

import (
	"context"
	"log/slog"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// StopSwitch is the owner's one switch over what starts by itself: an
// automation's due time, a request from outside and a meeting's start
// (ADR-0450 decision 23).
type StopSwitch struct {
	// On says nothing starts by itself now.
	On bool
	// ReleasedAt is when it was last turned off, zero for never.
	ReleasedAt time.Time
}

// ErrStopped is a message that would start a task by itself while the
// owner's switch stops all that does. Nothing is kept of it.
var ErrStopped = errorx.New(errorx.KindFailedPrecondition,
	"nothing starts by itself: the owner's stop switch is on")

// StopSwitch implements Service.
func (s *service) StopSwitch(ctx context.Context) (StopSwitch, error) {
	return s.repository.StopSwitch(ctx)
}

// Unended implements Service.
func (s *service) Unended(ctx context.Context, automation string) (bool, error) {
	return s.repository.Unended(ctx, automation)
}

// SetStopSwitch implements Service. The stops are kept with the switch,
// so one the daemon cannot hear now is sent by a later Deliver.
func (s *service) SetStopSwitch(ctx context.Context, on bool) error {
	if err := s.keepStopSwitch(ctx, on); err != nil || !on {
		return err
	}
	owed, err := s.repository.StopsOwed(ctx)
	if err != nil {
		return err
	}
	for _, task := range owed {
		if !task.Message.ByItself {
			continue
		}
		s.tellOver(task.Message.ID)
		s.refused.Delete(task.Message.ID)
		if err := waits(task, s.stopOwed(ctx, task)); err != nil {
			slog.WarnContext(ctx, "a task was not stopped by the stop switch",
				"message", task.Message.ID, "bot", task.Bot, "error", err)
		}
	}
	return nil
}

// keepStopSwitch keeps the switch under the lock Send reads it and
// keeps a message under, so that no task starts between the two.
func (s *service) keepStopSwitch(ctx context.Context, on bool) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()
	return s.repository.SetStopSwitch(ctx, on, s.now())
}

// maySelfStart is ErrStopped for a message that starts by itself while
// the switch is on.
func (s *service) maySelfStart(ctx context.Context, m Message) error {
	if !m.ByItself {
		return nil
	}
	held, err := s.repository.StopSwitch(ctx)
	if err == nil && held.On {
		err = ErrStopped
	}
	return err
}
