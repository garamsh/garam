package worker

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

const (
	// roundEvery is how often the turns in hand are read.
	roundEvery = 2 * time.Second
	// failedGone is why a turn whose side Bot is gone failed.
	failedGone Why = "its bot is gone from this PC"
)

// Run gives and reads the workers' turns until ctx ends, and reports
// each failure once by failed.
func (s *Service) Run(ctx context.Context, failed func(error)) {
	ticker := time.NewTicker(roundEvery)
	defer ticker.Stop()
	last := ""
	for {
		switch err := s.Round(ctx); {
		case ctx.Err() != nil:
			return
		case err == nil:
			last = ""
		case err.Error() != last:
			last = err.Error()
			failed(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.touch:
		}
	}
}

// Round reads every turn in hand once and gives those there is room for.
func (s *Service) Round(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// A turn an earlier process gave goes on only once its side Bot holds
	// what it may now.
	if !s.followed {
		if err := s.sides.Follow(ctx); err != nil {
			return errorx.Wrap(err, "give the workers' bots what they hold")
		}
		s.followed = true
	}
	given, err := s.repository.TurnsIn(ctx, TurnGiven)
	if err != nil {
		return err
	}
	var failed []error
	for _, t := range given {
		if err := s.follow(ctx, t); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(append(failed, s.give(ctx))...)
}

// follow reads the turn in hand t and keeps how it stands.
func (s *Service) follow(ctx context.Context, t Turn) error {
	w, err := s.repository.Worker(ctx, t.Worker)
	if err != nil {
		return err
	}
	now := s.now()
	why, until, err := s.leads.Held(ctx, w.Bot)
	if err != nil {
		return errorx.Wrap(err, "read whether a lead's workers are held")
	}
	// A usage limit holds back the next turn: this one meets it itself.
	if why == WhyLeadStopped || why == WhyStopSwitch {
		if err := s.daemon.Stop(ctx, w.SideBot); err != nil {
			return errorx.Wrap(err, "stop a worker's bot")
		}
		if _, err := s.repository.RequeueTurn(ctx, t.ID, Event{Kind: EventHeld, Why: why, Until: until}, now); err != nil {
			return err
		}
		return s.sides.Follow(ctx)
	}
	if now.Sub(t.Began) >= MaxTurn {
		return s.finish(ctx, w, t, "", WhyTooLong)
	}
	p, err := s.daemon.Read(ctx, w.SideBot, t.ID)
	switch {
	case errors.Is(err, ErrGone):
		return s.finish(ctx, w, t, "", failedGone)
	case err != nil:
		return errorx.Wrap(err, "read a worker's turn")
	case p.Ended:
		return s.finish(ctx, w, t, p.Result, p.Failed)
	case !p.Given:
		// The app ended between keeping the turn as given and giving it.
		if err := s.sides.Follow(ctx); err != nil {
			return errorx.Wrap(err, "give a worker's bot what it holds")
		}
		return errorx.Wrap(s.daemon.Give(ctx, w.SideBot, t.ID, t.Words), "give a worker's turn")
	case p.Waits != "":
		_, err = s.repository.Apply(ctx, w.ID, Event{Kind: EventHeld, Why: p.Waits, Until: p.Until}, now)
		return err
	case w.State == StateWaiting:
		_, err = s.repository.Apply(ctx, w.ID, Event{Kind: EventBegan}, now)
		return err
	}
	return nil
}

// finish stops the side Bot, so that nothing of the turn runs on, and
// keeps how it ended.
func (s *Service) finish(ctx context.Context, w Worker, t Turn, result string, failed Why) error {
	if err := s.daemon.Stop(ctx, w.SideBot); err != nil {
		return errorx.Wrap(err, "stop a worker's bot")
	}
	if _, err := s.repository.EndTurn(ctx, t.ID, result, failed, s.now()); err != nil {
		return err
	}
	return s.sides.Follow(ctx)
}

// waiting answers the queued turns that may begin, and keeps for the
// others what holds them.
func (s *Service) waiting(ctx context.Context) ([]queued, error) {
	turns, err := s.repository.TurnsIn(ctx, TurnQueued)
	if err != nil {
		return nil, err
	}
	var (
		ready []queued
		seen  = map[string]bool{}
	)
	for _, t := range turns {
		if seen[t.Worker] {
			continue
		}
		seen[t.Worker] = true
		w, err := s.repository.Worker(ctx, t.Worker)
		if err != nil {
			return nil, err
		}
		// One with a turn in hand reads as working, or as what holds it.
		inHand, err := s.inHand(ctx, t.Worker)
		if err != nil {
			return nil, err
		}
		if inHand {
			continue
		}
		why, until, err := s.leads.Held(ctx, w.Bot)
		if err != nil {
			return nil, errorx.Wrap(err, "read whether a lead's workers are held")
		}
		held := Event{Kind: EventHeld, Why: why, Until: until}
		if why == "" {
			held.Why = WhyRoom
		}
		if w, err = s.repository.Apply(ctx, w.ID, held, s.now()); err != nil {
			return nil, err
		}
		if why == "" {
			ready = append(ready, queued{turn: t, worker: w})
		}
	}
	return ready, nil
}

func (s *Service) inHand(ctx context.Context, id string) (bool, error) {
	turns, err := s.repository.Turns(ctx, id)
	return slices.ContainsFunc(turns, func(t Turn) bool { return t.State == TurnGiven }), err
}

// give begins the waiting turns there is room for. One that cannot
// begin waits for the next round and keeps no other from beginning.
func (s *Service) give(ctx context.Context) error {
	ready, err := s.waiting(ctx)
	if err != nil || len(ready) == 0 {
		return err
	}
	memory, err := s.daemon.Memory(ctx)
	if err != nil {
		return errorx.Wrap(err, "read the memory of the PC's bots")
	}
	others, err := s.busy.InHand(ctx)
	if err != nil {
		return errorx.Wrap(err, "count the turns in hand")
	}
	given, err := s.repository.TurnsIn(ctx, TurnGiven)
	if err != nil {
		return err
	}
	var failed []error
	for workers := len(given); len(ready) > 0 && room(memory, others, workers); {
		i := next(ready, s.served)
		q := ready[i]
		ready = slices.Delete(ready, i, i+1)
		begun, err := s.begin(ctx, q)
		if begun {
			workers++
			s.begun++
			s.served[q.worker.Bot] = s.begun
		}
		if err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// begin gives q's turn, and reports whether the turn is kept as given.
func (s *Service) begin(ctx context.Context, q queued) (bool, error) {
	if err := s.daemon.Declare(ctx, q.worker); err != nil {
		return false, errorx.Wrap(err, "make a worker's bot")
	}
	if err := s.sides.Follow(ctx); err != nil {
		return false, errorx.Wrap(err, "give a worker's bot what it holds")
	}
	// Kept as given before it is, so that an app that ends in between
	// asks the daemon and gives it no second time.
	if _, err := s.repository.BeginTurn(ctx, q.turn.ID, s.now()); err != nil {
		return false, err
	}
	// What the turn may use follows it being kept as in hand.
	if err := s.sides.Follow(ctx); err != nil {
		return true, errorx.Wrap(err, "give a worker's bot what it holds")
	}
	return true, errorx.Wrap(s.daemon.Give(ctx, q.worker.SideBot, q.turn.ID, q.turn.Words), "give a worker's turn")
}
