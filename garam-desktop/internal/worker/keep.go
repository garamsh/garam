package worker

import (
	"context"
	"errors"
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
	// is looked at again, and recheck one that was kept.
	checkAgain = time.Hour
	recheck    = 24 * time.Hour
)

// Chats puts garam's own lines into a lead's chat.
type Chats interface {
	// Dismissed says that w was dismissed as nobody spoke to it.
	Dismissed(ctx context.Context, w Worker) error
}

// dismissIdle dismisses the workers nobody has spoken to for idleFor.
// One at work is not idle.
func (s *Service) dismissIdle(ctx context.Context) error {
	all, err := s.repository.Workers(ctx, "")
	if err != nil {
		return err
	}
	var failed []error
	for _, w := range all {
		if w.State == StateDismissed || w.State == StateWorking || s.now().Sub(w.Spoken) < idleFor {
			continue
		}
		dismissed, err := s.dismiss(ctx, w.ID, WhyIdle)
		failed = append(failed, err)
		// The chat is told of each that stands dismissed: no later
		// round sees it as idle.
		if dismissed.State == StateDismissed {
			failed = append(failed, s.chats.Dismissed(ctx, dismissed))
		}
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
		failed = append(failed, s.settle(ctx, w.ID, false))
	}
	return errors.Join(failed...)
}

// settle cuts what a dismissed worker holds, stops its side Bot and
// deletes its folder where nothing was ever in it or nothing is proved
// to be lost by it, in that order. Where asNew is not set, it waits until the worker is due. It
// answers an error only where something of the worker may still hold or
// run: a folder that stays is no error.
func (s *Service) settle(ctx context.Context, id string, asNew bool) error {
	s.files.Lock()
	defer s.files.Unlock()
	w, err := s.repository.Worker(ctx, id)
	if err != nil {
		return err
	}
	if w.Kept == nil || (!asNew && s.now().Before(s.due[id])) {
		return nil
	}
	s.due[id] = s.now().Add(checkAgain)
	if err := s.stopSide(ctx, w); err != nil {
		return err
	}
	unused, err := s.unused(ctx, id)
	if err != nil {
		return err
	}
	if unused {
		// There is nothing to ask about. A deletion that fails is tried
		// again.
		if s.folders.Remove(ctx, w.SideBot) != nil {
			return nil
		}
		return s.gone(ctx, w.ID)
	}
	check, cancel := context.WithTimeout(ctx, checkFor)
	defer cancel()
	u, err := s.folders.Unsaved(check, w)
	keep, cancel := detached(ctx)
	defer cancel()
	switch {
	case errors.Is(err, ErrGone):
		// No folder is left to keep.
		return s.repository.SetKept(keep, id, nil)
	case err != nil:
		return nil
	}
	until := w.Since.Add(idleFor)
	if u.saved() && (!u.loose() || !s.now().Before(until)) {
		// A deletion that fails is checked anew from the start.
		if s.folders.RemoveChecked(ctx, w.SideBot, u.Checked) != nil {
			return nil
		}
		return s.gone(ctx, w.ID)
	}
	s.due[id] = s.now().Add(recheck)
	if u.saved() && until.Before(s.due[id]) {
		s.due[id] = until
	}
	return s.repository.SetKept(keep, id, &u.Bytes)
}

// stopSide takes from w's side Bot what it holds, then stops it and has
// no turn of w's run again.
func (s *Service) stopSide(ctx context.Context, w Worker) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refollow(ctx); err != nil {
		return err
	}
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
	delete(s.due, id)
	return s.repository.SetKept(ctx, id, nil)
}
