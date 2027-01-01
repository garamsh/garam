package linuxsetup

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/folders"
	"github.com/garamsh/garam/garam-desktop/internal/holder"
)

// Files are what garam's Linux has on this PC.
type Files struct {
	Folder bridge.Folder
	// Disks holds the disks, and Systems the systems that were brought.
	Disks, Systems string
	// Key removes the key of the logins.
	Key interface{ Remove() error }
}

// Work and Logins are the two disks (folders.Linux).
func (f Files) Work() string   { return filepath.Join(f.Disks, "work.img") }
func (f Files) Logins() string { return filepath.Join(f.Disks, "logins.img") }

// Holds is what removing it all removes, in bytes of the PC.
type Holds struct {
	// Work is the bots' folders and records, and Logins their sign-ins,
	// those that were put aside among them.
	Work   int64 `json:"work"`
	Logins int64 `json:"logins"`
	// System is what was downloaded and can be again.
	System int64 `json:"system"`
	// Organizations is how many bots of organizations would work no more
	// until they are brought to a PC again.
	Organizations int `json:"organizations"`
}

// Holds is what is there now.
func (f Files) Holds() (Holds, error) {
	var h Holds
	var err error
	if h.Work, err = holder.Room(f.Work()); err != nil {
		return Holds{}, err
	}
	if h.Logins, err = holder.Room(f.Logins()); err != nil {
		return Holds{}, err
	}
	aside, err := holder.PutAside(f.Logins())
	if err != nil {
		return Holds{}, err
	}
	for _, a := range aside {
		h.Logins += a.Bytes
	}
	err = filepath.WalkDir(f.Systems, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if e.Type().IsRegular() {
			n, err := holder.Room(path)
			h.System += n
			return err
		}
		return nil
	})
	return h, err
}

// removeAll removes the disks, the systems and the key. It is
// bridge.ErrRuns while a holder is there.
func (f Files) removeAll(ctx context.Context) (err error) {
	release, err := f.Folder.Alone(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	// A machine of a holder that was killed has the disk a moment longer.
	if _, statErr := os.Lstat(f.Work()); statErr == nil {
		runs, err := f.Folder.Runs(ctx, f.Work())
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, runs()) }()
	}
	aside, err := holder.PutAside(f.Logins())
	if err != nil {
		return err
	}
	for _, a := range aside {
		err = errors.Join(err, holder.RemoveAside(f.Logins(), a.Name))
	}
	if err != nil {
		return err
	}
	// The key goes after the disks it opens: one that is left without it is
	// of no use.
	why := folders.Linux{Disks: f.Disks}.Why()
	if err := errors.Join(holder.RemoveDisks(f.Work(), f.Logins()), os.RemoveAll(f.Systems), holder.Unsay(why)); err != nil {
		return err
	}
	return f.Key.Remove()
}

// Holds is what RemoveAll would remove.
func (s *Setup) Holds(ctx context.Context) (Holds, error) {
	h, err := s.Files.Holds()
	if err != nil {
		return Holds{}, err
	}
	if h.Organizations, err = s.Bots.Organizations(ctx); err != nil {
		return Holds{}, err
	}
	return h, nil
}

// RemoveAll removes the bots, ends the holder and removes all that
// garam's Linux has on this PC, the key of the logins and the login item
// among it. Where a bot is left, nothing of the Linux is removed.
func (s *Setup) RemoveAll(ctx context.Context) error {
	release, err := s.alone()
	if err != nil {
		return err
	}
	defer release()
	// While the Linux runs: a bot is deleted by its daemon where it can.
	if err := s.Bots.RemoveAll(ctx); err != nil {
		return err
	}
	// One that starts at sign-in would begin again between the two.
	if err := s.Login.Item.Unregister(); err != nil {
		return err
	}
	if err := s.Holding.Stop(ctx); err != nil {
		return err
	}
	return s.Files.removeAll(ctx)
}

// SignInAnew puts the disk of the logins aside for a new one and starts
// the Linux on it. It is the way out of OtherKey, which the person
// chooses.
func (s *Setup) SignInAnew(ctx context.Context) error {
	release, err := s.alone()
	if err != nil {
		return err
	}
	defer release()
	if err := s.Holding.Stop(ctx); err != nil {
		return err
	}
	if err := holder.SignInAnew(ctx, s.Files.Folder, s.Files.Work(), s.Files.Logins()); err != nil {
		return err
	}
	return s.Holding.Start(ctx)
}
