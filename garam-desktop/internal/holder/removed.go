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
	// bundle is where the app is, and program this process's in it.
	bundle, program string
	// file is the program that this process was started from, and place says
	// where such a file is now. It is fs.ErrNotExist once that was deleted.
	file  *os.File
	place func(*os.File) (string, error)

	look, removedFor time.Duration
}

// bundleOf is the app that program is in, and "" where it is in none. An app
// inside another, as one that starts at sign-in is, goes with the outer one.
func bundleOf(program string) string {
	at := strings.Index(program+"/", ".app/")
	if at < 0 {
		return ""
	}
	return program[:at+len(".app")]
}

// Bundle is the folder the app is.
func (a App) Bundle() string { return a.bundle }

// WaitRemoved returns nil once the person removed the app: it was away from
// its place for a minute, and what was there last is in the Trash or
// deleted. A folder that cannot be read, as that of a disk that was taken
// out, says nothing, and the minute begins anew.
func (a App) WaitRemoved(ctx context.Context) error {
	file := a.file
	follow := func(next *os.File) {
		if file != a.file {
			_ = file.Close()
		}
		file = next
	}
	defer func() { follow(nil) }()
	var since time.Time
	for {
		// An update puts another in its place, and deletes the one before.
		if next, err := os.Open(a.program); err == nil {
			follow(next)
		}
		switch {
		case !a.away(file):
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

// away says that the app was seen not to be in its place, and what was there
// last, file, not to be where a person may start it from.
func (a App) away(file *os.File) bool {
	names, err := os.ReadDir(filepath.Dir(a.bundle))
	if err != nil || slices.ContainsFunc(names, func(e fs.DirEntry) bool { return e.Name() == filepath.Base(a.bundle) }) {
		return false
	}
	now, err := a.place(file)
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
