package holder

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// asideAt is how the name of a disk of the logins that was put aside says
// when it was.
const asideAt = "20060102T150405.000"

// Aside is a disk of the logins that was put aside for a new one. It
// keeps what it held until the person removes it.
type Aside struct {
	// Name is what RemoveAside takes.
	Name string
	// At is when it was put aside.
	At time.Time
	// Bytes is the room it takes on the PC.
	Bytes int64
}

// asideName is the name of the disk of the logins at logins, put aside at
// at.
func asideName(logins string, at time.Time) string {
	ext := filepath.Ext(logins)
	return strings.TrimSuffix(filepath.Base(logins), ext) + "-" + at.UTC().Format(asideAt) + ext
}

// asideSince says when the disk of name was put aside, and false of a
// file that is no such disk of the one at logins.
func asideSince(logins, name string) (time.Time, bool) {
	ext := filepath.Ext(logins)
	at, ours := strings.CutPrefix(name, strings.TrimSuffix(filepath.Base(logins), ext)+"-")
	at, whole := strings.CutSuffix(at, ext)
	if !ours || !whole {
		return time.Time{}, false
	}
	when, err := time.Parse(asideAt, at)
	return when, err == nil
}

// PutAside is the disks of the logins that were put aside from the one at
// logins, the oldest first.
func PutAside(logins string) ([]Aside, error) {
	entries, err := os.ReadDir(filepath.Dir(logins))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var found []Aside
	for _, e := range entries {
		at, ok := asideSince(logins, e.Name())
		if !ok || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		found = append(found, Aside{Name: e.Name(), At: at, Bytes: room(info)})
	}
	slices.SortFunc(found, func(a, b Aside) int { return a.At.Compare(b.At) })
	return found, nil
}

// Room is what the file at path takes on the PC, and 0 where there is
// none.
func Room(path string) (int64, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return room(info), nil
}

// RemoveDisks removes the disks of the work and of the logins, and what
// is kept beside them. The caller has the Linux not run.
func RemoveDisks(work, logins string) error {
	p := &Program{Holder: &Holder{Work: work}, Logins: logins}
	var all error
	// A mark goes before its disk: one left beside a new disk says what is
	// not so of it.
	for _, path := range []string{p.daemonMark(), work, p.printMark(), logins} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			all = errors.Join(all, err)
		}
	}
	return all
}

// RemoveAside removes the disk of name that was put aside from the one at
// logins, and no other file.
func RemoveAside(logins, name string) error {
	if _, ok := asideSince(logins, name); !ok {
		return fmt.Errorf("%q is no disk of the logins that was put aside", name)
	}
	err := os.Remove(filepath.Join(filepath.Dir(logins), name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// SignInAnew puts the disk of the logins aside, which keeps what it
// holds, and makes a new one, on which the person signs in again. It is
// the way out of ErrOtherKey, for the person to choose. work is the disk
// of the work. It is bridge.ErrRuns while a holder is there.
func SignInAnew(ctx context.Context, folder bridge.Folder, work, logins string) (err error) {
	release, err := folder.Alone(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	p := &Program{Holder: &Holder{Folder: folder, Work: work}, Logins: logins}
	return p.changes(ctx, func() error {
		if _, err := os.Lstat(logins); errors.Is(err, fs.ErrNotExist) {
			return errors.Join(p.forgetPrint(), MakeLogins(logins))
		}
		return p.newLogins()
	})
}
