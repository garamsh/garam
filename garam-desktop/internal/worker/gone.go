package worker

import (
	"context"
	"errors"

	"github.com/garamsh/garam/lib/errorx"
)

// BotLeaving keeps that the lead bot is about to be deleted. It changes
// nothing of its workers: a deletion may still fail or be undone.
func (s *Service) BotLeaving(ctx context.Context, bot string) error {
	return s.repository.Leaving(ctx, bot)
}

// BotGone removes the records of the workers of a lead bot that the
// daemon has deleted, and has their side Bots hold nothing. One the
// daemon still holds is ErrState, and keeps its records.
func (s *Service) BotGone(ctx context.Context, bot string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	gone, err := s.leads.Gone(ctx, bot)
	if err != nil {
		return errorx.Wrap(err, "read whether a deleted bot is gone")
	}
	if !gone {
		return errorx.Wrap(ErrState, "the bot is not deleted yet")
	}
	if err := s.repository.Forget(ctx, bot); err != nil {
		return err
	}
	s.touched()
	return s.refollow(ctx)
}

// depart finishes the deletions the app did not see through, such as one
// it was closed during.
func (s *Service) depart(ctx context.Context) error {
	bots, err := s.repository.Departing(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, bot := range bots {
		if err := s.BotGone(ctx, bot); err != nil && !errors.Is(err, ErrState) {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}
