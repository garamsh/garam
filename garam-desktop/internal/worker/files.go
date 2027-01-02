package worker

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// checkFor is the most one check of a worker's folder takes.
const checkFor = 10 * time.Minute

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
// nowhere else. Anything u says against it counts.
func (u Unsaved) saved() bool {
	return u.Proved && !u.Unreadable && !slices.ContainsFunc(u.Clones, func(c UnsavedClone) bool {
		return c.Unreadable || len(c.Reasons) > 0
	})
}

// loose says whether the folder holds files outside its repositories.
func (u Unsaved) loose() bool { return u.More || len(u.Files) > 0 }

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

// furnish declares w's side Bot and makes its clones, answering them
// with where each begins. Where one cannot be made, nothing stays.
func (s *Service) furnish(ctx context.Context, w Worker) ([]Clone, error) {
	if len(w.Clones) == 0 {
		return nil, nil
	}
	if err := s.daemon.Declare(ctx, w); err != nil {
		return nil, errorx.Wrap(err, "make a worker's bot")
	}
	made := slices.Clone(w.Clones)
	for i, c := range made {
		base, err := s.folders.Clone(ctx, w, c)
		if err != nil {
			return nil, errors.Join(errorx.Wrap(err, "make a worker's clone"), s.discard(ctx, w.SideBot))
		}
		made[i].Base = base
	}
	return made, nil
}

// discard removes the folder of a worker that never started, in which
// nothing has run.
func (s *Service) discard(ctx context.Context, sideBot string) error {
	ctx, cancel := detached(ctx)
	defer cancel()
	return errorx.Wrap(s.folders.Remove(ctx, sideBot), "remove what was made for a worker")
}

// standing answers the worker id where its folder may still be there.
func (s *Service) standing(ctx context.Context, id string) (Worker, error) {
	w, err := s.repository.Worker(ctx, id)
	if err == nil && w.State == StateDismissed && w.Kept == nil {
		err = errorx.Wrap(ErrState, "the worker's files are gone")
	}
	return w, err
}

// Take brings p from the worker's folder to its lead's.
func (s *Service) Take(ctx context.Context, id string, p Pick) (Taking, error) {
	s.files.Lock()
	defer s.files.Unlock()
	w, err := s.standing(ctx, id)
	if err != nil {
		return Taking{}, err
	}
	t, err := s.folders.Take(ctx, w, p)
	if err != nil {
		return Taking{}, errorx.Wrap(err, "take from a worker")
	}
	for _, c := range w.Clones {
		if c.Name == p.Clone && t.Commit != "" {
			ctx, cancel := detached(ctx)
			defer cancel()
			c.Taken = t.Commit
			return t, s.repository.KeepClone(ctx, id, c)
		}
	}
	return t, nil
}

// Left answers what a dismissed worker's folder still holds.
func (s *Service) Left(ctx context.Context, id string) (Unsaved, error) {
	s.files.Lock()
	defer s.files.Unlock()
	w, err := s.standing(ctx, id)
	if err != nil {
		return Unsaved{}, err
	}
	if w.State != StateDismissed {
		return Unsaved{}, errorx.Wrap(ErrState, "the worker is not dismissed")
	}
	u, err := s.folders.Unsaved(ctx, w)
	return u, errorx.Wrap(err, "read what a worker left")
}

// DeleteFiles deletes the folder of a dismissed worker with what is
// nowhere else in it. It is the owner's alone: no bot's tool comes here.
func (s *Service) DeleteFiles(ctx context.Context, id string) error {
	s.files.Lock()
	defer s.files.Unlock()
	w, err := s.standing(ctx, id)
	if err != nil {
		return err
	}
	if w.State != StateDismissed {
		return errorx.Wrap(ErrState, "dismiss the worker first")
	}
	if err := s.stopSide(ctx, w); err != nil {
		return err
	}
	if err := s.folders.Remove(ctx, w.SideBot); err != nil {
		return errorx.Wrap(err, "delete a worker's folder")
	}
	return s.gone(ctx, w.ID)
}
