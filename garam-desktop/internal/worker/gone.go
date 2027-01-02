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
	ctx, cancel := detached(ctx)
	defer cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	identities, err := s.leads.Identities(ctx)
	if err != nil {
		return errorx.Wrap(err, "read whether a deleted bot is gone")
	}
	if _, held := identities[bot]; held {
		return errorx.Wrap(ErrState, "the bot is not deleted yet")
	}
	s.cancelCopies(bot)
	if err := s.repository.Forget(ctx, bot); err != nil {
		return err
	}
	s.touched()
	return s.refollow(ctx)
}

// BotStayed takes back BotLeaving: the daemon refused the deletion.
func (s *Service) BotStayed(ctx context.Context, bot string) error {
	return s.repository.Stayed(ctx, bot)
}

// replaced removes the records of the workers of a lead that was deleted
// and made again under its name: the new bot has none of them. The
// caller holds mu.
func (s *Service) replaced(ctx context.Context) error {
	kept, err := s.repository.Leads(ctx)
	if err != nil || len(kept) == 0 {
		return err
	}
	identities, err := s.leads.Identities(ctx)
	if err != nil {
		return errorx.Wrap(err, "read which bots were made again")
	}
	removed := false
	for _, lead := range kept {
		now := identities[lead.Bot]
		if now == "" || lead.Identity == "" || now == lead.Identity {
			continue
		}
		s.cancelCopies(lead.Bot)
		if err := s.repository.ForgetOthers(ctx, lead.Bot, now); err != nil {
			return err
		}
		removed = true
	}
	if !removed {
		return nil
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
