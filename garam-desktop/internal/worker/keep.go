package worker

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

const (
	// idleFor is how long nobody speaks to a worker before it is
	// dismissed, and how long files outside its clones are kept
	// (ADR-0505 decisions 12 and 14).
	idleFor = 7 * 24 * time.Hour
	// checkAgain is when a folder that could not be checked or deleted
	// is looked at again, retryStop one whose bot could not be stopped,
	// and recheck one that was kept.
	checkAgain = time.Hour
	retryStop  = time.Minute
	recheck    = 24 * time.Hour
	// restEvery bounds how often a held worker is written.
	restEvery = time.Minute
)

// Chats puts garam's own lines into a lead's chat.
type Chats interface {
	// Dismissed says that w was dismissed as nobody spoke to it.
	Dismissed(ctx context.Context, w Worker) error
}

// errNotIdle keeps a worker that stopped being idle from being
// dismissed as one.
var errNotIdle = errorx.New(errorx.KindFailedPrecondition, "the worker is not idle")

// idle says whether nobody has spoken to w for idleFor while nothing
// held it: one at work, with a turn still to run, or whose lead is
// stopped is not idle. s.mu is held.
func (s *Service) idle(ctx context.Context, w Worker) (bool, error) {
	if w.State == StateDismissed || w.State == StateWorking {
		return false, nil
	}
	why, _, err := s.leads.Held(ctx, w.Bot)
	if err != nil {
		return false, errorx.Wrap(err, "read whether a lead's workers are held")
	}
	now := s.now()
	if why == WhyLeadStopped || why == WhyStopSwitch {
		// The count begins once it is no longer held.
		if now.Sub(w.IdleFrom) < restEvery {
			return false, nil
		}
		return false, s.repository.Rest(ctx, w.ID, now)
	}
	turns, err := s.repository.Turns(ctx, w.ID)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(turns, func(t Turn) bool { return t.State == TurnQueued }) {
		return false, nil
	}
	from := latest(w.Spoken, w.IdleFrom)
	switch w.State {
	case StateDone, StateAsking, StateFailed, StateStopped:
		// A turn that ended while the app was off is read first.
		from = latest(from, w.Since)
	}
	return now.Sub(from) >= idleFor, nil
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// dismissIdle dismisses the workers that are idle, and tells the chats
// of those not yet told.
func (s *Service) dismissIdle(ctx context.Context) error {
	all, err := s.repository.Workers(ctx, "")
	if err != nil {
		return err
	}
	var failed []error
	for _, w := range all {
		if w.State == StateDismissed {
			continue
		}
		if _, err := s.dismiss(ctx, w.ID, WhyIdle); !errors.Is(err, errNotIdle) {
			failed = append(failed, err)
		}
	}
	return errors.Join(append(failed, s.tellDismissed(ctx))...)
}

// tellDismissed tells each lead's chat of a worker dismissed as idle,
// again until it is told.
func (s *Service) tellDismissed(ctx context.Context) error {
	all, err := s.repository.Workers(ctx, "")
	if err != nil {
		return err
	}
	var failed []error
	for _, w := range all {
		if !w.Untold {
			continue
		}
		if err := s.chats.Dismissed(ctx, w); err != nil {
			failed = append(failed, err)
			continue
		}
		failed = append(failed, s.repository.ToldDismissed(ctx, w.ID))
	}
	return errors.Join(failed...)
}

// tidy settles the folders of dismissed workers that are due: those an
// earlier process left, those that could not be settled and those whose
// time has come.
func (s *Service) tidy(ctx context.Context) error {
	all, err := s.repository.Workers(ctx, "")
	if err != nil {
		return err
	}
	var failed []error
	for _, w := range all {
		if w.State != StateDismissed || w.Kept == nil {
			continue
		}
		_, err := s.settle(ctx, w.ID, false)
		failed = append(failed, err)
	}
	return errors.Join(failed...)
}

// sweep removes the side Bots that were being made for a worker that
// was never kept.
func (s *Service) sweep(ctx context.Context) error {
	names, err := s.repository.Unmade(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, name := range names {
		abandoned, err := s.abandoned(ctx, name)
		if abandoned {
			err = s.discard(ctx, name)
		}
		failed = append(failed, err)
	}
	return errors.Join(failed...)
}

// abandoned says whether no start is making name and no worker has it.
func (s *Service) abandoned(ctx context.Context, name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.making[name] {
		return false, nil
	}
	_, kept, err := s.repository.BySideBot(ctx, name)
	if err != nil || !kept {
		return err == nil, err
	}
	return false, s.repository.Made(ctx, name)
}

// lock holds the folder of the worker id until unlock, and gives up
// where ctx ends first.
func (s *Service) lock(ctx context.Context, id string) (unlock func(), err error) {
	s.dueMu.Lock()
	held := s.files[id]
	if held == nil {
		held = make(chan struct{}, 1)
		s.files[id] = held
	}
	s.dueMu.Unlock()
	select {
	case held <- struct{}{}:
		return func() { <-held }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Service) dueAt(id string) time.Time {
	s.dueMu.Lock()
	defer s.dueMu.Unlock()
	return s.due[id]
}

func (s *Service) setDue(id string, at time.Time) {
	s.dueMu.Lock()
	defer s.dueMu.Unlock()
	s.due[id] = at
}

// settle cuts what a dismissed worker holds, stops its side Bot and
// deletes its folder where nothing was ever in it or nothing is proved
// to be lost by it, in that order. Where asNew is not set, it waits
// until the worker is due. It answers what the check found of a folder
// that stays, and an error only where something of the worker may still
// hold or run: a folder that stays is no error.
func (s *Service) settle(ctx context.Context, id string, asNew bool) (*Unsaved, error) {
	unlock, err := s.lock(ctx, id)
	if err != nil {
		return nil, err
	}
	defer unlock()
	w, err := s.repository.Worker(ctx, id)
	if err != nil {
		return nil, err
	}
	if w.Kept == nil || (!asNew && s.now().Before(s.dueAt(id))) {
		return nil, nil
	}
	s.setDue(id, s.now().Add(checkAgain))
	if err := s.stopSide(ctx, w); err != nil {
		s.setDue(id, s.now().Add(retryStop))
		return nil, err
	}
	unused, err := s.unused(ctx, id)
	if err != nil {
		return nil, err
	}
	if unused {
		// There is nothing to ask about. A deletion that fails is tried
		// again.
		_ = s.remove(ctx, w)
		return nil, nil
	}
	check, cancel := context.WithTimeout(ctx, checkFor)
	defer cancel()
	u, err := s.folders.Unsaved(check, w)
	keep, cancel := detached(ctx)
	defer cancel()
	switch {
	case errors.Is(err, ErrGone):
		// No folder is left to keep.
		return nil, s.repository.SetKept(keep, id, nil)
	case errors.Is(err, ErrNoFolder) && w.Removing:
		// The removal asked for took the folder, and its answer or the
		// Bot's deletion was lost.
		_ = s.remove(ctx, w)
		return nil, nil
	case err != nil:
		return nil, nil
	}
	if w.FilesSeen.IsZero() && u.loose() {
		w.FilesSeen = s.now()
	}
	if err := s.found(keep, w, u); err != nil {
		return nil, err
	}
	until := w.FilesSeen.Add(idleFor)
	if u.saved() && (!u.loose() || !s.now().Before(until)) {
		// A deletion that fails is checked anew from the start.
		if s.removeChecked(ctx, w, u.Checked) != nil {
			return &u, nil
		}
		return nil, s.gone(ctx, w.ID)
	}
	next := s.now().Add(recheck)
	if u.saved() && until.Before(next) {
		next = until
	}
	s.setDue(id, next)
	return &u, nil
}

// found keeps what a check that answered says of w's folder, which is
// there.
func (s *Service) found(ctx context.Context, w Worker, u Unsaved) error {
	if w.Removing {
		if err := s.repository.SetRemoving(ctx, w.ID, false); err != nil {
			return err
		}
	}
	if u.loose() {
		if err := s.repository.SawFiles(ctx, w.ID, s.now()); err != nil {
			return err
		}
	}
	return s.repository.SetKept(ctx, w.ID, &u.Bytes)
}

// removeChecked removes w's folder as the check checked saw it.
func (s *Service) removeChecked(ctx context.Context, w Worker, checked string) error {
	if err := s.repository.SetRemoving(ctx, w.ID, true); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, checkFor)
	defer cancel()
	return s.folders.RemoveChecked(ctx, w.SideBot, checked)
}

// remove deletes w's side Bot with whatever its folder holds, and keeps
// that it is gone.
func (s *Service) remove(ctx context.Context, w Worker) error {
	call, cancel := context.WithTimeout(ctx, checkFor)
	defer cancel()
	if err := s.folders.Remove(call, w.SideBot); err != nil {
		return err
	}
	return s.gone(ctx, w.ID)
}

// stopSide takes from w's side Bot what it holds, then stops it and has
// no turn of w's run again.
func (s *Service) stopSide(ctx context.Context, w Worker) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refollow(ctx); err != nil {
		return err
	}
	return s.stopTurns(ctx, w)
}

// stopForOwner stops w's side Bot before its owner deletes it. What it
// holds goes with it, so another worker's secrets that cannot be taken
// back do not keep the owner from deleting.
func (s *Service) stopForOwner(ctx context.Context, w Worker) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refollow(ctx); err != nil {
		slog.WarnContext(ctx, "what the workers' bots hold was not taken back", "error", err)
	}
	return s.stopTurns(ctx, w)
}

func (s *Service) stopTurns(ctx context.Context, w Worker) error {
	turns, err := s.repository.Turns(ctx, w.ID)
	if err != nil {
		return err
	}
	ids := make([]string, len(turns))
	for i, t := range turns {
		ids[i] = t.ID
	}
	return errorx.Wrap(s.daemon.End(ctx, w.SideBot, ids), "stop a worker's bot")
}

// unused says whether no turn of the worker id ever began and no clone
// was asked for it, as read once nothing of it holds or runs. A turn is
// kept as given before the daemon has it, and one taken back has run. A
// clone is kept with its worker only once it is made, so each one asked
// for a worker that is kept is among its clones.
func (s *Service) unused(ctx context.Context, id string) (bool, error) {
	w, err := s.repository.Worker(ctx, id)
	if err != nil {
		return false, err
	}
	turns, err := s.repository.Turns(ctx, id)
	if err != nil {
		return false, err
	}
	ran := slices.ContainsFunc(turns, func(t Turn) bool { return t.State != TurnDropped || t.Ran != 0 })
	return !ran && len(w.Clones) == 0, nil
}

// gone keeps that the worker's folder is no longer there.
func (s *Service) gone(ctx context.Context, id string) error {
	ctx, cancel := detached(ctx)
	defer cancel()
	s.dueMu.Lock()
	delete(s.due, id)
	s.dueMu.Unlock()
	return s.repository.SetKept(ctx, id, nil)
}
