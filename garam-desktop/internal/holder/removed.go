package holder

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	// removedFor is how long an app has to be away before it counts as
	// removed. An update puts another in its place at once.
	removedFor = time.Minute
	// removedLook is how often it is looked for.
	removedLook = 5 * time.Second
)

// App is the app a holder belongs to. macOS tells nobody that a person
// removed an app, so the holder looks.
type App struct {
	// bundle is where the app is.
	bundle string
	// now is where the app that this process was started from is now. It is
	// fs.ErrNotExist once that was deleted.
	now func() (string, error)

	look, removedFor time.Duration
}

// WaitRemoved returns nil once the person removed the app: it was away from
// its place for a minute, and what this process was started from is in the
// Trash or deleted. A folder that cannot be read, as that of a disk that
// was taken out, says nothing, and the minute begins anew.
func (a App) WaitRemoved(ctx context.Context) error {
	var since time.Time
	for {
		switch {
		case !a.away():
			since = time.Time{}
		case since.IsZero():
			since = time.Now()
		case time.Since(since) >= a.removedFor:
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(a.look):
		}
	}
}

// away says that the app was seen not to be in its place, nor anywhere else
// a person may start it from.
func (a App) away() bool {
	names, err := os.ReadDir(filepath.Dir(a.bundle))
	if err != nil || slices.ContainsFunc(names, func(e fs.DirEntry) bool { return e.Name() == filepath.Base(a.bundle) }) {
		return false
	}
	now, err := a.now()
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	return err == nil && inTrash(now)
}

// inTrash says whether path is in a Trash: a person's, or that of another
// disk.
func inTrash(path string) bool {
	return slices.ContainsFunc(strings.Split(path, "/"), func(part string) bool { return part == ".Trash" || part == ".Trashes" })
}
