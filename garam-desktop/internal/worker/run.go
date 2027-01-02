package worker

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	// roundEvery is how often the turns in hand are read.
	roundEvery = 2 * time.Second
	// retryHeld is how long a turn taken back for a usage limit or a
	// sign-in is left, where nothing says when that is over.
	retryHeld = 5 * time.Minute
	// listWithin bounds the listing of all the tools of one round, so that
	// a connector's server that is slow to answer holds up no other worker.
	listWithin = 10 * time.Second
)

// Run gives and reads the workers' turns, and apart from that looks
// after their folders and makes their copies, until ctx ends, and reports
// each failure once by failed. A folder takes long to check or to copy
// into, and holds up no turn.
func (s *Service) Run(ctx context.Context, failed func(error)) {
	var (
		one sync.Mutex
		wg  sync.WaitGroup
	)
	report := func(err error) {
		one.Lock()
		defer one.Unlock()
		failed(err)
	}
	wg.Go(func() { every(ctx, nil, s.keep, report) })
	wg.Go(func() {
		every(ctx, s.copyTouch, func(ctx context.Context) error {
			jobs, err := s.copiesOwed(ctx)
			// Each apart, so that one repository holds up no other worker.
			for _, job := range jobs {
				wg.Go(func() {
					if err := job(ctx); err != nil && ctx.Err() == nil {
						report(err)
					}
				})
			}
			return err
		}, report)
	})
	every(ctx, s.touch, s.turns, report)
	wg.Wait()
}

// every does do now and again, and at once when touched.
func every(ctx context.Context, touched <-chan struct{}, do func(context.Context) error, failed func(error)) {
	ticker := time.NewTicker(roundEvery)
	defer ticker.Stop()
	last := ""
	for {
		switch err := do(ctx); {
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
		case <-touched:
		}
	}
}

// Round does once what Run does.
func (s *Service) Round(ctx context.Context) error {
	jobs, err := s.copiesOwed(ctx)
	failed := []error{err}
	for _, job := range jobs {
		failed = append(failed, job(ctx))
	}
	return errors.Join(append(failed, s.turns(ctx), s.keep(ctx))...)
}

// keep looks after the workers' lifetimes and folders once.
func (s *Service) keep(ctx context.Context) error {
	return errors.Join(s.depart(ctx), s.dismissIdle(ctx), s.tidy(ctx), s.reclaim(ctx))
}

// turns follows the turns in hand and gives those there is room for.
func (s *Service) turns(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var failed []error
	// Before a turn of them is followed or given.
	if err := s.replaced(ctx); err != nil {
		failed = append(failed, err)
	}
	// What an earlier process, or a Follow that failed, left the side
	// Bots holding. A turn is ended or held whether or not this succeeds.
	if !s.followed {
		if err := s.refollow(ctx); err != nil {
			failed = append(failed, err)
		}
	}
	given, err := s.repository.TurnsIn(ctx, TurnGiven)
	if err != nil {
		return err
	}
	listing, cancel := context.WithTimeout(ctx, listWithin)
	defer cancel()
	for _, t := range given {
		if err := s.follow(ctx, listing, t); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(append(failed, s.give(ctx, listing))...)
}

// refollow has the side Bots hold what they may now. Where it fails,
// the next round does it again.
func (s *Service) refollow(ctx context.Context) error {
	err := s.sides.Follow(ctx)
	s.followed = err == nil
	return errorx.Wrap(err, "give the workers' bots what they hold")
}

// follow reads the turn in hand t and keeps how it stands.
func (s *Service) follow(ctx, listing context.Context, t Turn) error {
	// It may have ended while another's tools were listed.
	if kept, found, err := s.repository.Turn(ctx, t.ID); err != nil || !found || kept.State != TurnGiven {
		return err
	}
	w, err := s.repository.Worker(ctx, t.Worker)
	if err != nil {
		return err
	}
	now := s.now()
	why, until, err := s.leads.Held(ctx, w.Bot)
	if err != nil {
		return errorx.Wrap(err, "read whether a lead's workers are held")
	}
	// A usage limit of the lead holds back the next turn: this one meets
	// it itself.
	if why == WhyLeadStopped || why == WhyStopSwitch {
		return s.hold(ctx, w, t, Event{Kind: EventHeld, Why: why, Until: until})
	}
	p, err := s.daemon.Read(ctx, w.SideBot, t.ID)
	switch {
	case errors.Is(err, ErrGone):
		return s.finish(ctx, w, t, "", WhyBotGone)
	case err == nil && p.Ended:
		// How it ended is told however long ago that was.
		return s.finish(ctx, w, t, p.Result, p.Failed)
	case t.Ran+now.Sub(t.Began) >= MaxTurn:
		return s.finish(ctx, w, t, "", WhyTooLong)
	case err != nil:
		return errorx.Wrap(err, "read a worker's turn")
	case p.Waits != "":
		// Nothing runs, so it leaves its place to another.
		return s.hold(ctx, w, t, Event{Kind: EventHeld, Why: p.Waits, Until: p.Until})
	case !p.Given || p.Stopped:
		// The app ended between keeping the turn as given and giving it,
		// or between stopping its Bot and taking it back.
		if err := s.refollow(ctx); err != nil {
			return err
		}
		return s.hand(ctx, listing, w, t)
	case w.State == StateWaiting:
		_, err = s.repository.Apply(ctx, w.ID, Event{Kind: EventBegan}, now)
		return err
	}
	return nil
}

// hold stops the side Bot and takes its turn back, to go on once
// nothing holds it.
func (s *Service) hold(ctx context.Context, w Worker, t Turn, held Event) error {
	if err := s.daemon.Suspend(ctx, w.SideBot); err != nil {
		return errorx.Wrap(err, "stop a worker's bot")
	}
	ctx, cancel := detached(ctx)
	defer cancel()
	if _, err := s.repository.RequeueTurn(ctx, t.ID, held, s.now()); err != nil {
		return err
	}
	// A run is not held for a turn that waits: it would be renewed for as
	// long as the wait.
	if err := s.leave(ctx, w.Bot, t.ID); err != nil {
		return errors.Join(err, s.refollow(ctx))
	}
	return s.refollow(ctx)
}

// leave has the run of a turn that was taken back end.
func (s *Service) leave(ctx context.Context, bot, turn string) error {
	if s.runs == nil {
		return nil
	}
	return s.runs.Leave(ctx, bot, turn)
}

// finish ends the turn at the daemon, so that nothing of it runs on or
// again, stops the side Bot, so that nothing it started is left between
// turns (ADR-0505 decision 12), and keeps how it ended.
func (s *Service) finish(ctx context.Context, w Worker, t Turn, result string, failed Why) error {
	if err := s.daemon.End(ctx, w.SideBot, []string{t.ID}); err != nil {
		return errorx.Wrap(err, "stop a worker's bot")
	}
	if err := s.daemon.Suspend(ctx, w.SideBot); err != nil {
		return errorx.Wrap(err, "stop a worker's bot")
	}
	ctx, cancel := detached(ctx)
	defer cancel()
	if _, err := s.repository.EndTurn(ctx, t.ID, result, failed, s.now()); err != nil {
		return err
	}
	return s.refollow(ctx)
}

// resting says whether a turn that was taken back for a usage limit or a
// sign-in is to be left, with its worker standing at status.
func resting(status Status, t Turn, now time.Time) bool {
	if t.Ran == 0 || (status.Why != WhyUsageLimit && status.Why != WhySignIn) {
		return false
	}
	if !status.Until.IsZero() {
		return now.Before(status.Until)
	}
	return now.Sub(status.Since) < retryHeld
}

// waiting answers the queued turns that may begin, and keeps for the
// others what holds them.
func (s *Service) waiting(ctx context.Context) ([]queued, error) {
	turns, err := s.repository.TurnsIn(ctx, TurnQueued)
	if err != nil {
		return nil, err
	}
	owed, err := s.repository.Uncopied(ctx)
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
		if inHand || s.taking[t.Worker] || s.holds[w.Bot] > 0 || slices.Contains(owed, w.SideBot) {
			continue
		}
		why, until, err := s.leads.Held(ctx, w.Bot)
		if err != nil {
			return nil, errorx.Wrap(err, "read whether a lead's workers are held")
		}
		now := s.now()
		if why == "" && (resting(w.Status, t, now) || now.Sub(s.signedOut[t.ID]) < retrySignedOut) {
			continue
		}
		held := Event{Kind: EventHeld, Why: why, Until: until}
		if why == "" {
			held.Why = WhyRoom
		}
		to, err := Next(w.Status, held, now)
		if err != nil {
			return nil, errorx.Wrap(err, "hold a worker")
		}
		// A round that changes nothing writes nothing.
		if to.State != w.State || to.Why != w.Why || !to.Until.Equal(w.Until) {
			if w, err = s.repository.Apply(ctx, w.ID, held, now); err != nil {
				return nil, err
			}
			// It may have begun at garam and not been given.
			if why == WhyLeadStopped || why == WhyStopSwitch {
				if err := s.leave(ctx, w.Bot, t.ID); err != nil {
					return nil, err
				}
			}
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
func (s *Service) give(ctx, listing context.Context) error {
	ready, err := s.waiting(ctx)
	if err != nil || len(ready) == 0 {
		return err
	}
	memory, err := s.daemon.Memory(ctx)
	if err != nil {
		return errorx.Wrap(err, "read the memory of the PC's bots")
	}
	var failed []error
	// asked are the bots garam did not answer in this round: their other
	// turns wait for the next.
	asked := map[string]bool{}
	for len(ready) > 0 {
		// Counted before each: mu is left while a worker's tools are
		// listed, and other turns begin meanwhile.
		others, err := s.busy.InHand(ctx)
		if err != nil {
			return errors.Join(append(failed, errorx.Wrap(err, "count the turns in hand"))...)
		}
		given, err := s.repository.TurnsIn(ctx, TurnGiven)
		if err != nil {
			return errors.Join(append(failed, err)...)
		}
		if !room(memory, others, len(given)) {
			break
		}
		i := next(ready, s.served)
		q := ready[i]
		ready = slices.Delete(ready, i, i+1)
		if asked[q.worker.Bot] {
			continue
		}
		begun, err := s.begin(ctx, listing, q)
		if errors.Is(err, message.ErrRunAsked) {
			asked[q.worker.Bot], err = true, nil
		}
		if begun {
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
func (s *Service) begin(ctx, listing context.Context, q queued) (bool, error) {
	// Asked before its Bot is declared: a worker that was dismissed since
	// the round began would have its Bot made again.
	if may, err := s.mayBegin(ctx, q); !may {
		return false, err
	}
	if err := s.daemon.Declare(ctx, q.worker); err != nil {
		return false, errorx.Wrap(err, "make a worker's bot")
	}
	if err := s.refollow(ctx); err != nil {
		return false, err
	}
	if ok, err := s.runBegins(ctx, q); !ok {
		return false, err
	}
	// Kept as given before it is, so that an app that ends in between
	// asks the daemon and gives it no second time.
	if _, err := s.repository.BeginTurn(ctx, q.turn.ID, s.now()); err != nil {
		return false, err
	}
	// What the turn may use follows it being kept as in hand.
	if err := s.refollow(ctx); err != nil {
		return true, err
	}
	return true, s.hand(ctx, listing, q.worker, q.turn)
}

// mayBegin says whether q's turn still waits and nothing holds it.
func (s *Service) mayBegin(ctx context.Context, q queued) (bool, error) {
	t, found, err := s.repository.Turn(ctx, q.turn.ID)
	if err != nil || !found || t.State != TurnQueued || s.holds[q.worker.Bot] > 0 || s.taking[q.worker.ID] {
		return false, err
	}
	why, _, err := s.leads.Held(ctx, q.worker.Bot)
	if err != nil {
		return false, errorx.Wrap(err, "read whether a lead's workers are held")
	}
	return why == "", nil
}

// hand lists w's tools and gives its Bot the turn t, which is kept as
// given. A turn that something holds by then is left to the next round.
func (s *Service) hand(ctx, listing context.Context, w Worker, t Turn) error {
	listed := s.list(listing, w.SideBot, t.ID)
	// The worker may have been stopped, and its lead held, while its
	// tools were listed.
	kept, found, err := s.repository.Turn(ctx, t.ID)
	if err != nil || !found || kept.State != TurnGiven || s.holds[w.Bot] > 0 {
		return errors.Join(listed, err)
	}
	why, _, err := s.leads.Held(ctx, w.Bot)
	if err != nil || why == WhyLeadStopped || why == WhyStopSwitch {
		return errors.Join(listed, err)
	}
	return errors.Join(listed, errorx.Wrap(s.daemon.Give(ctx, w.SideBot, t.ID, t.Words), "give a worker's turn"))
}

// list has the tools of a worker put for its turn, as far as they are
// listed by ctx's end. A list that is short of some, or that cannot be
// put, keeps no turn from being given. The caller holds mu, which it
// leaves meanwhile, as a connector's server says what tools it has.
func (s *Service) list(ctx context.Context, sideBot, turn string) error {
	if s.ready == nil {
		return nil
	}
	s.mu.Unlock()
	defer s.mu.Lock()
	return errorx.Wrap(s.ready(ctx, sideBot, turn), "list a worker's tools")
}
