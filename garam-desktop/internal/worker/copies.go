package worker

import (
	"context"
	"errors"
	"slices"

	"github.com/garamsh/garam/lib/errorx"
)

// copying is the making of one worker's copies by this process.
type copying struct {
	running bool
	cancel  context.CancelFunc
}

// errUnfinished is the failure of a worker whose copies were left
// unfinished: by an app that ended, or by an earlier failure.
var errUnfinished = errors.New("its copies were not finished: dismiss it and start another")

// reasonRunes bounds the words a failure to copy is kept in.
const reasonRunes = 500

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
			failed = append(failed, s.failCopies(ctx, w, errUnfinished))
		case c != nil && !c.running:
			c.running = true
			jobs = append(jobs, func(ctx context.Context) error { return s.makeCopies(ctx, w.ID) })
		}
	}
	return jobs, errors.Join(failed...)
}

// makeCopies makes the copies of the worker id with its folder held. A
// worker that is stopped meanwhile gets them all the same, and one that
// is dismissed gets no more.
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
	unlock, err := s.lock(call, id)
	if err != nil {
		return ctx.Err()
	}
	defer unlock()
	w, err := s.repository.Worker(call, id)
	if err != nil || w.State == StateDismissed {
		return err
	}
	err = s.furnish(call, w)
	switch {
	case ctx.Err() != nil:
		// The app is ending: the next one fails the worker.
		return ctx.Err()
	case call.Err() != nil:
		// Dismissed: the dismissal removes the folder.
		return nil
	case err == nil:
		if err = s.copied(ctx, w); err == nil {
			return nil
		}
	}
	discarded := s.discard(ctx, w.SideBot)
	s.mu.Lock()
	defer s.mu.Unlock()
	return errors.Join(err, discarded, s.failCopies(ctx, w, err))
}

// copied keeps that w's copies are made, unless its lead changed while
// they were: a switch or a deletion may have begun and ended meanwhile.
func (s *Service) copied(ctx context.Context, w Worker) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.stands(ctx, w); err != nil {
		return err
	}
	return s.repository.Copied(ctx, w.SideBot)
}

// failCopies ends as failed the turn the worker waits with, which wakes
// its lead with why. A worker that was stopped has none, and is failed
// once it is told more. s.mu is held.
func (s *Service) failCopies(ctx context.Context, w Worker, why error) error {
	turns, err := s.repository.Turns(ctx, w.ID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(turns, func(t Turn) bool { return t.State == TurnQueued })
	if i < 0 {
		return nil
	}
	words := []rune(why.Error())
	if len(words) > reasonRunes {
		words = words[:reasonRunes]
	}
	_, err = s.repository.FailTurn(ctx, turns[i].ID, Why(words), s.now())
	return errorx.Wrap(err, "fail a worker that got no copies")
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
