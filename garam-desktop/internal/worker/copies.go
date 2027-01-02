package worker

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// copying is the making of one worker's copies by this process.
type copying struct {
	// bot is the worker's lead.
	bot     string
	running bool
	cancel  context.CancelFunc
}

// retry is when a folder that could not be removed is tried again, and
// how long was waited for it.
type retry struct {
	at   time.Time
	wait time.Duration
}

const (
	// copiesAtOnce bounds the copies made at once in the whole app.
	copiesAtOnce = 2
	// reasonRunes bounds the words a failure to copy is kept in.
	reasonRunes = 500
)

// startAnother is what a lead does about a worker that got no copies.
const startAnother = ": dismiss it and start another"

// unfinished is why a worker failed whose copies an earlier process left.
const unfinished = "its copies were not finished" + startAnother

// Refusal says whether err refuses what was asked, in words made to be
// read by whoever asked. Anything else may name what is on this PC.
func Refusal(err error) bool {
	return slices.ContainsFunc([]errorx.Kind{
		errorx.KindInvalidArgument, errorx.KindNotFound, errorx.KindAlreadyExists,
		errorx.KindPermissionDenied, errorx.KindFailedPrecondition, errorx.KindResourceExhausted,
	}, func(k errorx.Kind) bool { return errorx.IsKind(err, k) })
}

// whyNot is why what was not made, in words for the worker's lead and its
// owner: a refusal as it is, and nothing else a program said.
func whyNot(what string, err error) string {
	reason := "the PC could not do it"
	if Refusal(err) {
		reason = err.Error()
	}
	words := []rune(what + " could not be made: " + reason)
	if most := reasonRunes - len(startAnother); len(words) > most {
		words = words[:most]
	}
	return string(words) + startAnother
}

func (s *Service) touchCopies() {
	select {
	case s.copyTouch <- struct{}{}:
	default:
	}
}

// copiesOwed answers the making of each worker's copies that is not yet
// running, and fails the workers that wait for copies nobody is to make.
func (s *Service) copiesOwed(ctx context.Context) ([]func(context.Context) error, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sides, err := s.repository.Uncopied(ctx)
	if err != nil {
		return nil, err
	}
	var (
		jobs   []func(context.Context) error
		failed []error
	)
	for _, side := range sides {
		w, found, err := s.repository.BySideBot(ctx, side)
		if err != nil || !found {
			failed = append(failed, err)
			continue
		}
		c := s.copying[w.ID]
		switch {
		case c == nil && w.State == StateWaiting:
			why, known := s.unmade[w.ID]
			if !known {
				why = unfinished
			}
			failed = append(failed, s.failCopies(ctx, w, why))
		case c != nil && !c.running && s.holds[w.Bot] == 0:
			c.running = true
			jobs = append(jobs, func(ctx context.Context) error { return s.makeCopies(ctx, w.ID) })
		}
	}
	return jobs, errors.Join(failed...)
}

// makeCopies makes the copies of the worker id with its folder held, as
// soon as fewer than copiesAtOnce are being made. A worker that is
// stopped meanwhile gets them all the same, and one that is dismissed or
// forgotten gets no more. What a program said of a failure is in the
// error answered and nowhere else.
func (s *Service) makeCopies(ctx context.Context, id string) error {
	call, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	// Before the worker is read, so that a dismissal either ends call or
	// is read here.
	if c := s.copying[id]; c != nil {
		c.cancel = cancel
	}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.copying, id)
		s.mu.Unlock()
		s.touched()
	}()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-call.Done():
		return ctx.Err()
	}
	unlock, err := s.lock(call, id)
	if err != nil {
		return ctx.Err()
	}
	defer unlock()
	w, err := s.repository.Worker(call, id)
	if errors.Is(err, ErrUnknown) || (err == nil && w.State == StateDismissed) {
		return nil
	}
	if err != nil {
		return err
	}
	what, err := s.furnish(call, w)
	if err == nil && call.Err() == nil {
		what = "its copies"
		err = s.keepCopied(call, w)
	}
	switch {
	case ctx.Err() != nil:
		// The app is ending: the next one fails the worker.
		return ctx.Err()
	case call.Err() != nil:
		// Dismissed, whose dismissal removes the folder, or forgotten
		// with its lead, which leaves that to here.
		if _, err := s.repository.Worker(ctx, id); errors.Is(err, ErrUnknown) {
			return s.discard(ctx, w.SideBot)
		}
		return nil
	case err == nil:
		return nil
	}
	// One that fails is tried again.
	removed := s.reclaimFolder(ctx, w)
	s.mu.Lock()
	defer s.mu.Unlock()
	return errors.Join(errorx.Wrap(err, "make "+what), removed, s.failCopies(ctx, w, whyNot(what, err)))
}

// keepCopied keeps that w has all its copies, where its lead is still the
// one that asked for them.
func (s *Service) keepCopied(ctx context.Context, w Worker) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.mayCopy(ctx, w); err != nil {
		return err
	}
	return s.repository.Copied(ctx, w.SideBot)
}

// mayCopy says whether w's lead is still the one that asked for its
// copies and is not held. The daemon finds what is copied by the lead's
// name, which another bot may bear by now. s.mu is held.
func (s *Service) mayCopy(ctx context.Context, w Worker) error {
	if s.holds[w.Bot] > 0 {
		return ErrHeld
	}
	return s.stands(ctx, w)
}

// failCopies ends as failed the turn the worker waits with, which wakes
// its lead with why. A worker that was stopped has none, and is failed
// with why once it is told more. s.mu is held.
func (s *Service) failCopies(ctx context.Context, w Worker, why string) error {
	s.unmade[w.ID] = why
	turns, err := s.repository.Turns(ctx, w.ID)
	if errors.Is(err, ErrUnknown) {
		return nil
	}
	if err != nil {
		return err
	}
	i := slices.IndexFunc(turns, func(t Turn) bool { return t.State == TurnQueued })
	if i < 0 {
		return nil
	}
	_, err = s.repository.FailTurn(ctx, turns[i].ID, Why(why), s.now())
	return errorx.Wrap(err, "fail a worker that got no copies")
}

// reclaimFolder removes what was made for a worker that gets no copies.
// Its folder is held. Nothing ran in it, so nothing is lost by it.
func (s *Service) reclaimFolder(ctx context.Context, w Worker) error {
	err := s.discard(ctx, w.SideBot)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		delete(s.retries, w.ID)
		s.cleared[w.ID] = true
		return nil
	}
	r := s.retries[w.ID]
	r.wait = min(max(2*r.wait, retryStop), recheck)
	r.at = s.now().Add(r.wait)
	s.retries[w.ID] = r
	return err
}

// reclaim removes, again where it failed before, what was made for the
// workers that got no copies and are to get none: those this process
// failed and those an earlier one left. A dismissed one is tidy's.
func (s *Service) reclaim(ctx context.Context) error {
	sides, err := s.repository.Uncopied(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, side := range sides {
		w, found, err := s.repository.BySideBot(ctx, side)
		if err != nil || !found {
			failed = append(failed, err)
			continue
		}
		failed = append(failed, s.reclaimDue(ctx, w.ID))
	}
	return errors.Join(failed...)
}

func (s *Service) reclaimDue(ctx context.Context, id string) error {
	due := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.copying[id] == nil && !s.cleared[id] && !s.now().Before(s.retries[id].at)
	}
	// Asked before the folder is waited for, which copying holds long.
	if !due() {
		return nil
	}
	unlock, err := s.lock(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	w, err := s.repository.Worker(ctx, id)
	if err != nil || w.State == StateWaiting || w.State == StateDismissed || !due() {
		return err
	}
	return s.reclaimFolder(ctx, w)
}

// stopCopying ends the making of the worker id's copies, so that what
// waits for its folder does not wait for them.
func (s *Service) stopCopying(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.copying[id]; c != nil && c.cancel != nil {
		c.cancel()
	}
}

// cancelCopies ends the making of the copies of the lead bot's workers.
// s.mu is held.
func (s *Service) cancelCopies(bot string) {
	for _, c := range s.copying {
		if c.bot == bot && c.cancel != nil {
			c.cancel()
		}
	}
}
