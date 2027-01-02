package linuxsetup

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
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
	// Programs holds the images of garam's programs that were brought.
	Programs string
	// Key removes the key of the logins.
	Key interface{ Remove() error }
	// Forget removes what the app keeps of what it gave the Linux, where it
	// is set.
	Forget func() error
	// Distributions are the Linux of a Windows PC, whose one disk is each
	// distribution's own, and is nil on a Mac.
	Distributions Distributions
}

// Distributions are garam's own on a Windows PC (wsl.Distributions).
type Distributions interface {
	// RemoveAll removes those garam made, and answers in left the names it
	// left because garam did not make them.
	RemoveAll(ctx context.Context) (left []string, err error)
}

// Work is the disk of the bots' work, and Logins that of their sign-ins
// (folders.Linux). A Windows PC has one disk, and Work is then the file
// that its holder locks, which is there from the first start.
func (f Files) Work() string {
	if f.Distributions != nil {
		return filepath.Join(f.Disks, holder.HeldName)
	}
	return filepath.Join(f.Disks, "work.img")
}
func (f Files) Logins() string { return filepath.Join(f.Disks, "logins.img") }

// work is the bytes that the work takes of the PC.
func (f Files) work() (int64, error) {
	if f.Distributions == nil {
		return holder.Room(f.Work())
	}
	disks, err := filepath.Glob(filepath.Join(f.Disks, "*", "ext4.vhdx"))
	if err != nil {
		return 0, err
	}
	var sum int64
	for _, disk := range disks {
		info, err := os.Stat(disk)
		if err != nil {
			return 0, err
		}
		sum += info.Size()
	}
	return sum, nil
}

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
	if h.Work, err = f.work(); err != nil {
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
	for _, folder := range []string{f.Systems, f.Programs} {
		err = filepath.WalkDir(folder, func(path string, e fs.DirEntry, err error) error {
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
		if err != nil {
			return h, err
		}
	}
	return h, nil
}

// removingPath is the file that says that all of it is being removed
// (folders.Linux).
func (f Files) removingPath() string { return folders.Linux{Disks: f.Disks}.Removing() }

// removing says whether a removal of all of it has not ended. A file that
// cannot be looked at counts as there.
func (f Files) removing() bool {
	_, err := os.Lstat(f.removingPath())
	return !errors.Is(err, fs.ErrNotExist)
}

// stopped is what the holder stopped for want of room.
func (f Files) stopped() holder.Stopped {
	return holder.StoppedAt(folders.Linux{Disks: f.Disks}.Full())
}

// older says whether the programs that run are from before the app's.
func (f Files) older() bool {
	_, err := os.Lstat(folders.Linux{Disks: f.Disks}.Older())
	return err == nil
}

// markRemoving keeps that a removal began.
func (f Files) markRemoving() error {
	if err := os.MkdirAll(f.Disks, 0o700); err != nil {
		return err
	}
	return os.WriteFile(f.removingPath(), nil, 0o600)
}

// hold has no holder run and no machine have the disks until release. It
// is bridge.ErrRuns while a holder is there.
func (f Files) hold(ctx context.Context) (release func() error, err error) {
	// A PC whose holder never ran has no folder of the lock.
	if err := os.MkdirAll(string(f.Folder), 0o700); err != nil {
		return nil, err
	}
	alone, err := f.Folder.Alone(ctx)
	if err != nil {
		return nil, err
	}
	// A machine of a holder that was killed has the disk a moment longer.
	if _, err := os.Lstat(f.Work()); errors.Is(err, fs.ErrNotExist) {
		return alone, nil
	}
	runs, err := f.Folder.Runs(ctx, f.Work())
	if err != nil {
		return nil, errors.Join(err, alone())
	}
	return func() error { return errors.Join(runs(), alone()) }, nil
}

// remove removes the disks, the systems, the key and what was kept beside
// them, and then the mark of the removal. The caller holds (hold).
func (f Files) remove(ctx context.Context, log *slog.Logger) error {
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
	at := folders.Linux{Disks: f.Disks}
	if err := errors.Join(f.removeDisks(ctx, log), os.RemoveAll(f.Systems), os.RemoveAll(f.Programs), holder.Unsay(at.Why())); err != nil {
		return err
	}
	// A Windows PC keeps no key.
	if f.Key != nil {
		if err := f.Key.Remove(); err != nil {
			return err
		}
	}
	if f.Forget != nil {
		if err := f.Forget(); err != nil {
			return err
		}
	}
	// What was left half made, and the person's choice of the login item.
	left, err := filepath.Glob(filepath.Join(f.Disks, ".new-*"))
	if err != nil {
		return err
	}
	for _, path := range append(left, at.LoginOff(), at.Full(), at.Older()) {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return os.Remove(f.removingPath())
}

func (f Files) removeDisks(ctx context.Context, log *slog.Logger) error {
	if f.Distributions == nil {
		return holder.RemoveDisks(f.Work(), f.Logins())
	}
	left, err := f.Distributions.RemoveAll(ctx)
	if len(left) > 0 {
		log.Warn("distributions that garam did not make are left", "names", left)
	}
	if err != nil {
		return err
	}
	if err := os.Remove(f.Work()); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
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
// among it. Where a bot is left, nothing of the Linux is removed. One
// that did not end is asked for again: until it did, nothing is set up
// and no holder holds the Linux.
func (s *Setup) RemoveAll(ctx context.Context) (err error) {
	release, err := s.alone()
	if err != nil {
		return err
	}
	defer release()
	s.mu.Lock()
	s.removal, s.removed = true, nil
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.removal, s.removed = false, err
	}()
	if err := s.Files.markRemoving(); err != nil {
		return err
	}
	// A choice of the login item that was under way ends first.
	s.login.Lock()
	s.login.Unlock() //nolint:staticcheck // it is waited for, and nothing is done under it
	reached, err := s.Bots.Reached(ctx)
	if err != nil {
		return err
	}
	// While the Linux runs: a bot is deleted by its daemon where it can.
	if reached {
		if err := s.Bots.RemoveAll(ctx, true); err != nil {
			return err
		}
	}
	// One that starts at sign-in would begin again between the two.
	if err := s.Login.Item.Unregister(); err != nil {
		return err
	}
	if err := s.Holding.Stop(ctx); err != nil {
		return err
	}
	let, err := s.Files.hold(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, let()) }()
	// With the daemon gone for good: what is forgotten of a bot does not
	// come back as another's.
	if !reached {
		if err := s.Bots.RemoveAll(ctx, false); err != nil {
			return err
		}
	}
	if err := s.Files.remove(ctx, s.Log); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listed = false
	return nil
}

// Resume goes on with a removal of all of it that an app before this one
// did not end, so that what Status says of it is so. It does nothing
// where none was begun.
func (s *Setup) Resume(ctx context.Context) {
	if !s.Files.removing() {
		return
	}
	if err := s.RemoveAll(ctx); err != nil && !errors.Is(err, errBusy) {
		s.Log.Warn("garam's Linux was not removed", "error", err)
	}
}

// Aside are the disks of the logins that were put aside.
func (s *Setup) Aside() ([]holder.Aside, error) { return holder.PutAside(s.Files.Logins()) }

// RemoveAside removes the disk of name among them.
func (s *Setup) RemoveAside(name string) error {
	return holder.RemoveAside(s.Files.Logins(), name)
}

var errNotOtherKey = errors.New("the disk of the logins is not of another key")

// SignInAnew puts the disk of the logins aside for a new one and starts
// the Linux on it. It is the way out of OtherKey, which the person
// chooses, and of nothing else.
func (s *Setup) SignInAnew(ctx context.Context) error {
	if s.Files.removing() || s.Holding.There() || s.Holding.Why() != holder.WhyOtherKey {
		return errNotOtherKey
	}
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
	return s.start(ctx)
}
