package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// checkFor is the most one call about a worker's folder takes.
const checkFor = 10 * time.Minute

// ErrNoFolder is a check that found no folder. Unlike ErrGone it leaves
// no leave to delete, save where a removal was asked for already.
var ErrNoFolder = errorx.New(errorx.KindNotFound, "no folder of the worker was found")

// Unsaved is what of a worker's folder is nowhere else (ADR-0505
// decision 14). Its zero value proves nothing.
type Unsaved struct {
	// Proved says that every repository of the folder was checked and
	// holds nothing that is nowhere else.
	Proved bool
	Clones []UnsavedClone
	// Files are those outside every repository, and More says that
	// there are more than are named.
	Files []string
	More  bool
	// Unreadable says that some of the folder was not looked at.
	Unreadable bool
	Bytes      int64
	// Checked names this answer to RemoveChecked.
	Checked string
}

// UnsavedClone is one repository of the folder, and why it is not
// proved: no reason where it is.
type UnsavedClone struct {
	Path       string
	Reasons    []string
	Unreadable bool
}

// saved says whether u proves that no repository holds work that is
// nowhere else. Anything u says against it counts, and an answer with no
// name for RemoveChecked proves nothing.
func (u Unsaved) saved() bool {
	return u.Proved && u.Checked != "" && !u.Unreadable && !slices.ContainsFunc(u.Clones, UnsavedClone.unsaved)
}

// Unproved is how many repositories of u are not proved to lose nothing.
func (u Unsaved) Unproved() int {
	n := 0
	for _, c := range u.Clones {
		if c.unsaved() {
			n++
		}
	}
	return n
}

func (c UnsavedClone) unsaved() bool { return c.Unreadable || len(c.Reasons) > 0 }

// loose says whether the folder holds files outside its repositories.
func (u Unsaved) loose() bool { return u.More || len(u.Files) > 0 }

// ErrWorking is a worker with a turn in hand or to come, which may write
// its folder.
var ErrWorking = errorx.New(errorx.KindFailedPrecondition,
	"that worker is still working, and what it holds may change: take from it once its turn ended, or stop it first.")

// Pick is what a lead takes of a worker's: the branch of a clone, or
// files, brought as As.
type Pick struct {
	Clone string
	Files []string
	As    string
}

// Taking is what was brought: the commit the clone came with and the one
// taken, both empty for files.
type Taking struct {
	Base   string
	Commit string
}

// Folders is the workers' folders at the PC's daemon.
type Folders interface {
	// Clone makes c of the lead's repository in the folder of w's side
	// Bot and answers the commit it begins at.
	Clone(ctx context.Context, w Worker, c Clone) (string, error)
	// Take brings p from w's folder into the lead's.
	Take(ctx context.Context, w Worker, p Pick) (Taking, error)
	// Unsaved answers what of w's folder is nowhere else, ErrGone where
	// the side Bot is gone. A daemon that only finds no folder is not
	// that: ErrGone leaves nothing to keep. It is asked only once
	// nothing of w runs.
	Unsaved(ctx context.Context, w Worker) (Unsaved, error)
	// Remove deletes the side Bot with its folder, whatever is in it. One
	// that is gone is no error.
	Remove(ctx context.Context, sideBot string) error
	// RemoveChecked deletes them only where nothing ran in the folder
	// since the answer of Unsaved that checked names.
	RemoveChecked(ctx context.Context, sideBot, checked string) error
}

// furnish declares w's side Bot and makes its clones, keeping where each
// begins. The lead is asked after before each. Where it fails, what says
// which was not made.
func (s *Service) furnish(ctx context.Context, w Worker) (what string, err error) {
	if err := s.mayCopyNow(ctx, w); err != nil {
		return "its bot", err
	}
	if err := s.daemon.Declare(ctx, w); err != nil {
		return "its bot", err
	}
	for _, c := range w.Clones {
		what = fmt.Sprintf("its copy of %s at %s", c.Folder, c.Branch)
		if err := s.mayCopyNow(ctx, w); err != nil {
			return what, err
		}
		base, err := s.clone(ctx, w, c)
		if err != nil {
			return what, err
		}
		c.Base = base
		if err := s.repository.KeepClone(ctx, w.ID, c); err != nil {
			return what, err
		}
	}
	return what, nil
}

func (s *Service) mayCopyNow(ctx context.Context, w Worker) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mayCopy(ctx, w)
}

func (s *Service) clone(ctx context.Context, w Worker, c Clone) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkFor)
	defer cancel()
	base, err := s.folders.Clone(ctx, w, c)
	if err == nil && base == "" {
		err = errors.New("no commit was named for the copy")
	}
	return base, err
}

// discard removes the folder of a worker in which nothing has run.
func (s *Service) discard(ctx context.Context, sideBot string) error {
	ctx, cancel := detached(ctx)
	defer cancel()
	return errorx.Wrap(s.folders.Remove(ctx, sideBot), "remove what was made for a worker")
}

// owes says whether the worker's copies were not all made.
func (s *Service) owes(ctx context.Context, w Worker) (bool, error) {
	sides, err := s.repository.Uncopied(ctx)
	return slices.Contains(sides, w.SideBot), err
}

// standing answers the worker id where its folder may still be there.
func (s *Service) standing(ctx context.Context, id string) (Worker, error) {
	w, err := s.repository.Worker(ctx, id)
	if err == nil && w.State == StateDismissed && w.Kept == nil {
		err = errorx.Wrap(ErrState, "the worker's files are gone")
	}
	return w, err
}

// left answers the dismissed worker id whose folder may still be there,
// with its folder held until unlock.
func (s *Service) left(ctx context.Context, id string) (w Worker, unlock func(), err error) {
	if unlock, err = s.lock(ctx, id); err != nil {
		return Worker{}, nil, err
	}
	w, err = s.standing(ctx, id)
	if err == nil && w.State != StateDismissed {
		err = errorx.Wrap(ErrState, "dismiss the worker first")
	}
	if err != nil {
		unlock()
		return Worker{}, nil, err
	}
	return w, unlock, nil
}

// holdTurns keeps any turn of the worker id from being given until
// release, and fails with ErrWorking where one is in hand or to come.
func (s *Service) holdTurns(ctx context.Context, id string) (release func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	turns, err := s.repository.Turns(ctx, id)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(turns, func(t Turn) bool { return t.State == TurnQueued || t.State == TurnGiven }) {
		return nil, ErrWorking
	}
	s.taking[id] = true
	return func() {
		s.mu.Lock()
		delete(s.taking, id)
		s.mu.Unlock()
		s.touched()
	}, nil
}

// Take brings p from the worker's folder to its lead's. It fails with
// ErrWorking where a turn is in hand or to come, and none is given while
// it brings.
func (s *Service) Take(ctx context.Context, id string, p Pick) (Taking, error) {
	// Asked before the folder is waited for, which copying holds long.
	if err := s.copied(ctx, id); err != nil {
		return Taking{}, err
	}
	unlock, err := s.lock(ctx, id)
	if err != nil {
		return Taking{}, err
	}
	defer unlock()
	w, err := s.standing(ctx, id)
	if err != nil {
		return Taking{}, err
	}
	release, err := s.holdTurns(ctx, id)
	if err != nil {
		return Taking{}, err
	}
	defer release()
	if err := s.copied(ctx, id); err != nil {
		return Taking{}, err
	}
	call, cancel := context.WithTimeout(ctx, checkFor)
	defer cancel()
	t, err := s.folders.Take(call, w, p)
	if err != nil {
		return Taking{}, errorx.Wrap(err, "take from a worker")
	}
	for _, c := range w.Clones {
		if c.Name == p.Clone && t.Commit != "" {
			ctx, cancel := detached(ctx)
			defer cancel()
			c.Taken = t.Commit
			// What was taken is taken: a record that fails is no
			// failure of it.
			if err := s.repository.KeepClone(ctx, id, c); err != nil {
				slog.WarnContext(ctx, "the commit taken from a worker was not kept", "worker", id, "error", err)
			}
		}
	}
	return t, nil
}

// copied is ErrState for a worker whose copies were not all made.
func (s *Service) copied(ctx context.Context, id string) error {
	w, err := s.repository.Worker(ctx, id)
	if err != nil {
		return err
	}
	owed, err := s.owes(ctx, w)
	if err == nil && owed {
		err = errorx.Wrap(ErrState, "that worker has not got its copies: there is nothing to take")
	}
	return err
}

// Left answers what a dismissed worker's folder still holds.
func (s *Service) Left(ctx context.Context, id string) (Unsaved, error) {
	w, unlock, err := s.left(ctx, id)
	if err != nil {
		return Unsaved{}, err
	}
	defer unlock()
	call, cancel := context.WithTimeout(ctx, checkFor)
	defer cancel()
	u, err := s.folders.Unsaved(call, w)
	if err != nil {
		return Unsaved{}, errorx.Wrap(err, "read what a worker left")
	}
	keep, cancel := detached(ctx)
	defer cancel()
	return u, s.found(keep, w, u)
}

// DeleteFiles deletes the folder of a dismissed worker with what is
// nowhere else in it, as the check checked names saw it. It is the
// owner's alone: no bot's tool comes here.
func (s *Service) DeleteFiles(ctx context.Context, id, checked string) error {
	if checked == "" {
		return errorx.Wrap(ErrState, "look at what is left before deleting it")
	}
	w, unlock, err := s.left(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.stopForOwner(ctx, w); err != nil {
		return err
	}
	if err := s.removeChecked(ctx, w, checked); err != nil {
		return errorx.Wrap(err, "delete a worker's folder")
	}
	return s.gone(ctx, w.ID)
}

// DeleteUnread deletes the folder of a dismissed worker whose contents
// cannot be read, whatever is in it. It is the owner's alone, who is to
// be told that the contents are unknown. One that can be read is deleted
// by DeleteFiles.
func (s *Service) DeleteUnread(ctx context.Context, id string) error {
	w, unlock, err := s.left(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.stopForOwner(ctx, w); err != nil {
		return err
	}
	call, cancel := context.WithTimeout(ctx, checkFor)
	defer cancel()
	_, err = s.folders.Unsaved(call, w)
	if err == nil {
		return errorx.Wrap(ErrState, "what is left can be read: look at it, then delete what you saw")
	}
	// A caller that stopped waiting says nothing of the folder.
	if err := ctx.Err(); err != nil {
		return err
	}
	return errorx.Wrap(s.remove(ctx, w), "delete a worker's folder")
}
