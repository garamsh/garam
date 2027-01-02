package worker

import (
	"context"
	"errors"
	"slices"
)

// HoldBots has no worker of the lead bots start or take a turn until
// release, which is called once.
func (s *Service) HoldBots(bots []string) (release func()) {
	bots = slices.Clone(bots)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, bot := range bots {
		s.holds[bot]++
	}
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, bot := range bots {
			if s.holds[bot]--; s.holds[bot] == 0 {
				delete(s.holds, bot)
			}
		}
		s.touched()
	}
}

// Unfinished says whether a worker of the bot is working, waits to, or
// has asked its bot and takes a turn once answered.
func (s *Service) Unfinished(ctx context.Context, bot string) (bool, error) {
	all, err := s.repository.Workers(ctx, bot)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(all, func(w Worker) bool {
		return w.State == StateWorking || w.State == StateWaiting || w.State == StateAsking
	}), nil
}

// StopBot stops every worker of the bot, of every chat.
func (s *Service) StopBot(ctx context.Context, bot string, by Why) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.repository.Workers(ctx, bot)
	if err != nil {
		return err
	}
	var failed []error
	for _, w := range all {
		if w.State == StateDismissed {
			continue
		}
		if _, err := s.end(ctx, w.ID, Event{Kind: EventStopped, Why: by}); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}
